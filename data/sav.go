package data

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/htmlindex"
)

// readSav reads an SPSS system file (.sav, also .zsav): uncompressed, bytecode-compressed
// and zlib-compressed data, variable and value labels, user-missing values, long names,
// very long strings and the character encoding. Format: PSPP's description of the
// system file format.
func readSav(path string) (*Dataset, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := &savReader{f: f, br: bufio.NewReaderSize(f, 1<<16), path: path}
	return r.read()
}

type savVar struct {
	typ       int32 // 0 numeric, >0 string width, -1 continuation
	shortName string
	label     []byte
	nMissing  int32
	missing   []float64
	index     int // position in the case, in 8-byte elements
	segments  int // 8-byte elements this record occupies (1 for numeric)
	longName  string
	veryLong  int // total width for very long strings (subtype 14)
	skip      bool
}

type savReader struct {
	path   string
	f      *os.File
	br     *bufio.Reader
	order  binary.ByteOrder
	pos    int64
	enc    encoding.Encoding
	encSet bool
}

func (r *savReader) full(b []byte) error {
	n, err := io.ReadFull(r.br, b)
	r.pos += int64(n)
	if err != nil {
		return errSav("the file ends too early")
	}
	return nil
}

func (r *savReader) i32() (int32, error) {
	var b [4]byte
	if err := r.full(b[:]); err != nil {
		return 0, err
	}
	return int32(r.order.Uint32(b[:])), nil
}

func (r *savReader) f64() (float64, error) {
	var b [8]byte
	if err := r.full(b[:]); err != nil {
		return 0, err
	}
	return math.Float64frombits(r.order.Uint64(b[:])), nil
}

func (r *savReader) bytes(n int) ([]byte, error) {
	if n < 0 || n > 1<<28 {
		return nil, errSav("a record has an impossible size")
	}
	b := make([]byte, n)
	return b, r.full(b)
}

type savError string

func (e savError) Error() string { return "this SPSS file can't be read: " + string(e) }
func errSav(s string) error      { return savError(s) }

func (r *savReader) read() (*Dataset, error) {
	head := make([]byte, 176)
	if err := r.full(head); err != nil {
		return nil, errSav("it is shorter than an SPSS header")
	}
	magic := string(head[:4])
	if magic != "$FL2" && magic != "$FL3" {
		return nil, errSav("it doesn't start like an SPSS .sav file")
	}
	layout := head[64:68]
	switch {
	case binary.LittleEndian.Uint32(layout) == 2 || binary.LittleEndian.Uint32(layout) == 3:
		r.order = binary.LittleEndian
	case binary.BigEndian.Uint32(layout) == 2 || binary.BigEndian.Uint32(layout) == 3:
		r.order = binary.BigEndian
	default:
		return nil, errSav("unknown byte order")
	}
	compression := int32(r.order.Uint32(head[72:76]))
	ncases := int32(r.order.Uint32(head[80:84]))
	bias := math.Float64frombits(r.order.Uint64(head[84:92]))
	if compression != 0 && bias == 0 {
		bias = 100
	}

	var vars []*savVar
	elem := 0
	sysmis := -math.MaxFloat64
	type labelSet struct {
		pairs []ValueLabel
		raw   [][8]byte
		idx   []int32
	}
	var sets []*labelSet
	var longNames, veryLong []byte
	var ncases64 int64 = -1

loop:
	for {
		rt, err := r.i32()
		if err != nil {
			return nil, err
		}
		switch rt {
		case 2:
			v := &savVar{}
			if v.typ, err = r.i32(); err != nil {
				return nil, err
			}
			hasLabel, _ := r.i32()
			v.nMissing, _ = r.i32()
			if _, err = r.bytes(8); err != nil { // print and write formats
				return nil, err
			}
			name, err := r.bytes(8)
			if err != nil {
				return nil, err
			}
			v.shortName = strings.TrimRight(string(name), " ")
			if hasLabel == 1 {
				n, _ := r.i32()
				lab, err := r.bytes(int((n + 3) / 4 * 4))
				if err != nil {
					return nil, err
				}
				v.label = lab[:n]
			}
			if v.nMissing != 0 {
				n := v.nMissing
				if n < 0 {
					n = -n
				}
				if n > 3 {
					return nil, errSav("a variable has more than three missing values")
				}
				for k := int32(0); k < n; k++ {
					x, err := r.f64()
					if err != nil {
						return nil, err
					}
					v.missing = append(v.missing, x)
				}
			}
			v.index = elem
			elem++
			v.segments = 1
			if v.typ == -1 {
				if len(vars) == 0 {
					return nil, errSav("a continuation comes before any variable")
				}
				vars[len(vars)-1].segments++
				continue
			}
			vars = append(vars, v)
		case 3:
			n, err := r.i32()
			if err != nil {
				return nil, err
			}
			if n < 0 || n > 1<<24 {
				return nil, errSav("impossible number of value labels")
			}
			s := &labelSet{}
			for k := int32(0); k < n; k++ {
				var raw [8]byte
				if err := r.full(raw[:]); err != nil {
					return nil, err
				}
				var l [1]byte
				if err := r.full(l[:]); err != nil {
					return nil, err
				}
				pad := (int(l[0])+1+7)/8*8 - 1
				lab, err := r.bytes(pad)
				if err != nil {
					return nil, err
				}
				s.raw = append(s.raw, raw)
				s.pairs = append(s.pairs, ValueLabel{Label: string(lab[:l[0]])})
			}
			rt4, err := r.i32()
			if err != nil || rt4 != 4 {
				return nil, errSav("value labels are not followed by their variables")
			}
			nv, _ := r.i32()
			if nv < 0 || nv > 1<<24 {
				return nil, errSav("impossible number of labelled variables")
			}
			for k := int32(0); k < nv; k++ {
				ix, err := r.i32()
				if err != nil {
					return nil, err
				}
				s.idx = append(s.idx, ix)
			}
			sets = append(sets, s)
		case 6:
			n, _ := r.i32()
			if _, err := r.bytes(int(n) * 80); err != nil {
				return nil, err
			}
		case 7:
			sub, _ := r.i32()
			size, _ := r.i32()
			count, err := r.i32()
			if err != nil {
				return nil, err
			}
			body, err := r.bytes(int(size) * int(count))
			if err != nil {
				return nil, err
			}
			switch sub {
			case 3: // machine integer info: character code
				if len(body) >= 32 && !r.encSet {
					code := int32(r.order.Uint32(body[28:32]))
					if e := codepage(code); e != nil {
						r.enc = e
					}
				}
			case 4: // machine floating-point info
				if len(body) >= 8 {
					sysmis = math.Float64frombits(r.order.Uint64(body[:8]))
				}
			case 13:
				longNames = body
			case 14:
				veryLong = body
			case 16:
				if len(body) >= 16 {
					ncases64 = int64(r.order.Uint64(body[8:16]))
				}
			case 20:
				if e, err := htmlindex.Get(strings.TrimSpace(string(body))); err == nil {
					r.enc, r.encSet = e, true
				}
			}
		case 999:
			if _, err := r.i32(); err != nil {
				return nil, err
			}
			break loop
		default:
			return nil, errSav(fmt.Sprintf("unknown record type %d", rt))
		}
	}

	dec := func(b []byte) string {
		b = bytes.TrimRight(b, " \x00")
		if r.enc != nil {
			if s, err := r.enc.NewDecoder().Bytes(b); err == nil {
				return string(s)
			}
		}
		return string(b)
	}

	// Long names: SHORT=Long pairs separated by tabs.
	byShort := map[string]*savVar{}
	for _, v := range vars {
		byShort[strings.ToUpper(v.shortName)] = v
	}
	for _, pair := range strings.Split(dec(longNames), "\t") {
		if k, val, ok := strings.Cut(pair, "="); ok {
			if v := byShort[strings.ToUpper(strings.TrimSpace(k))]; v != nil {
				v.longName = val
			}
		}
	}
	// Very long strings: SHORT=width pairs separated by NUL and tab. The variable's
	// segments of 255 bytes follow as separate records, which belong to it.
	for _, pair := range strings.FieldsFunc(string(veryLong), func(c rune) bool { return c == 0 || c == '\t' }) {
		k, val, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		w, err := strconv.Atoi(strings.TrimSpace(val))
		if v := byShort[strings.ToUpper(strings.TrimSpace(k))]; v != nil && err == nil {
			v.veryLong = w
		}
	}
	for i := 0; i < len(vars); i++ {
		if n := vars[i].veryLong; n > 255 {
			segs := (n + 251) / 252
			for k := 1; k < segs && i+k < len(vars); k++ {
				vars[i+k].skip = true
			}
		}
	}

	ds := &Dataset{Source: r.path}
	type col struct {
		v   *savVar
		out int
	}
	var cols []col
	for _, v := range vars {
		if v.skip {
			continue
		}
		name := v.longName
		if name == "" {
			name = dec([]byte(v.shortName))
		}
		dv := Var{Name: name, Label: dec(v.label), Text: v.typ != 0}
		if v.typ == 0 && v.nMissing != 0 {
			m := v.missing
			switch {
			case v.nMissing > 0:
				dv.MissingCodes = append(dv.MissingCodes, m...)
			case v.nMissing == -2:
				dv.MissingRanges = append(dv.MissingRanges, [2]float64{m[0], m[1]})
			case v.nMissing == -3:
				dv.MissingRanges = append(dv.MissingRanges, [2]float64{m[0], m[1]})
				dv.MissingCodes = append(dv.MissingCodes, m[2])
			}
		}
		cols = append(cols, col{v, len(ds.Vars)})
		ds.Vars = append(ds.Vars, dv)
	}
	// Value labels for numeric variables (index is 1-based in 8-byte elements).
	byIndex := map[int]int{}
	for _, c := range cols {
		byIndex[c.v.index+1] = c.out
	}
	for _, s := range sets {
		for _, ix := range s.idx {
			o, ok := byIndex[int(ix)]
			if !ok || ds.Vars[o].Text {
				continue
			}
			for k, raw := range s.raw {
				ds.Vars[o].ValueLabels = append(ds.Vars[o].ValueLabels, ValueLabel{
					Value: math.Float64frombits(r.order.Uint64(raw[:])),
					Label: dec([]byte(s.pairs[k].Label)),
				})
			}
		}
	}

	// Data.
	var src io.Reader = r.br
	if compression == 2 {
		zr, err := r.zsavStream()
		if err != nil {
			return nil, err
		}
		src = zr
	}
	var next func() (float64, []byte, bool, error)
	switch compression {
	case 0:
		next = func() (float64, []byte, bool, error) {
			var b [8]byte
			if _, err := io.ReadFull(src, b[:]); err != nil {
				return 0, nil, true, nil
			}
			return math.Float64frombits(r.order.Uint64(b[:])), b[:], false, nil
		}
	case 1, 2:
		bc := &bytecode{r: bufio.NewReader(src), order: r.order, bias: bias, sysmis: sysmis}
		next = bc.next
	default:
		return nil, errSav("unknown compression")
	}

	width := elem
	ds.cols = make([][]float64, len(ds.Vars))
	textAt := map[int]bool{}
	for _, c := range cols {
		if c.v.typ != 0 {
			textAt[c.v.index] = true
		}
	}
	numAt := make([]int, width)
	for i := range numAt {
		numAt[i] = -1
	}
	for _, c := range cols {
		if c.v.typ == 0 {
			numAt[c.v.index] = c.out
		}
	}
	expected := int64(ncases)
	if ncases64 >= 0 {
		expected = ncases64
	}
	rows := 0
	for {
		if expected >= 0 && int64(rows) == expected {
			break
		}
		for e := 0; e < width; e++ {
			x, _, eof, err := next()
			if err != nil {
				return nil, err
			}
			if eof {
				if e == 0 {
					goto done
				}
				return nil, errSav("the last case is incomplete")
			}
			if o := numAt[e]; o >= 0 {
				if x == sysmis || math.IsNaN(x) {
					x = math.NaN()
				}
				ds.cols[o] = append(ds.cols[o], x)
			}
		}
		rows++
	}
done:
	ds.Rows = rows
	for i := range ds.Vars {
		if ds.Vars[i].Text {
			ds.cols[i] = nil
		}
	}
	return ds, nil
}

// codepage maps the character code of record 7/3 to an encoding.
func codepage(code int32) encoding.Encoding {
	switch code {
	case 65001:
		return nil // UTF-8: no decoding needed
	case 1252:
		return charmap.Windows1252
	case 1250:
		return charmap.Windows1250
	case 1251:
		return charmap.Windows1251
	case 28591, 3:
		return charmap.ISO8859_1
	}
	return nil
}

// zsavStream inflates the zlib blocks that follow the dictionary of a .zsav file.
func (r *savReader) zsavStream() (io.Reader, error) {
	var hdr [24]byte
	if err := r.full(hdr[:]); err != nil {
		return nil, err
	}
	trailerOfs := int64(r.order.Uint64(hdr[8:16]))
	trailerLen := int64(r.order.Uint64(hdr[16:24]))
	if trailerLen < 24 || trailerOfs < r.pos {
		return nil, errSav("the zlib trailer is damaged")
	}
	trailer := make([]byte, trailerLen)
	if _, err := r.f.ReadAt(trailer, trailerOfs); err != nil {
		return nil, errSav("the zlib trailer can't be read")
	}
	nBlocks := int(int32(r.order.Uint32(trailer[20:24])))
	if nBlocks < 0 || 24+nBlocks*24 > len(trailer) {
		return nil, errSav("the zlib trailer is damaged")
	}
	var readers []io.Reader
	for k := 0; k < nBlocks; k++ {
		e := trailer[24+k*24:]
		cofs := int64(r.order.Uint64(e[8:16]))
		csize := int64(int32(r.order.Uint32(e[20:24])))
		zr, err := zlib.NewReader(io.NewSectionReader(r.f, cofs, csize))
		if err != nil {
			return nil, errSav("a zlib block is damaged")
		}
		readers = append(readers, zr)
	}
	return io.MultiReader(readers...), nil
}

// bytecode decodes SPSS's simple compression: blocks of eight command bytes.
type bytecode struct {
	r      *bufio.Reader
	order  binary.ByteOrder
	bias   float64
	sysmis float64
	cmds   [8]byte
	k      int
	done   bool
}

func (b *bytecode) next() (float64, []byte, bool, error) {
	for {
		if b.done {
			return 0, nil, true, nil
		}
		if b.k == 0 || b.k == 8 {
			if _, err := io.ReadFull(b.r, b.cmds[:]); err != nil {
				b.done = true
				return 0, nil, true, nil
			}
			b.k = 0
		}
		c := b.cmds[b.k]
		b.k++
		switch {
		case c == 0:
			continue
		case c == 252:
			b.done = true
			return 0, nil, true, nil
		case c == 253:
			var raw [8]byte
			if _, err := io.ReadFull(b.r, raw[:]); err != nil {
				return 0, nil, false, errSav("the data ends inside a value")
			}
			return math.Float64frombits(b.order.Uint64(raw[:])), raw[:], false, nil
		case c == 254:
			return 0, []byte("        "), false, nil
		case c == 255:
			return b.sysmis, nil, false, nil
		default:
			return float64(c) - b.bias, nil, false, nil
		}
	}
}
