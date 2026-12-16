// Package data reads the data files researchers keep (SPSS, Excel, CSV and text) and
// writes them in the form Mplus reads: numbers only, no header, one missing symbol.
package data

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// ValueLabel is one SPSS value label.
type ValueLabel struct {
	Value float64
	Label string
}

// Var describes one column.
type Var struct {
	Name          string // as in the file
	Mplus         string // the name Mplus gets: letters, digits and _, at most 8 characters
	Label         string
	Text          bool   // holds text: left out of the Mplus data
	TextExample   string // the first value that isn't a number
	TextRow       int    // its row in the file (1-based, header counted)
	ValueLabels   []ValueLabel
	MissingCodes  []float64    // declared in the file (SPSS user-missing)
	MissingRanges [][2]float64 // declared in the file
}

// Dataset is a data file read into memory. Missing values are NaN.
type Dataset struct {
	Source string
	Vars   []Var
	Rows   int
	cols   [][]float64 // nil for text columns
	// Notes says what Ninety noticed and handled on its own while reading,
	// such as a separator, decimal commas or a column of row numbers.
	Notes []string
}

// Value returns row r of column c (NaN when missing).
func (d *Dataset) Value(c, r int) float64 { return d.cols[c][r] }

// Column returns the values of column c, nil for a text column.
func (d *Dataset) Column(c int) []float64 { return d.cols[c] }

// Formats lists the file types Read handles, by extension.
var Formats = []string{".sav", ".zsav", ".xlsx", ".xlsm", ".csv", ".tsv", ".txt"}

// Convertible reports whether Read handles path. Plain .dat files go to Mplus as they are.
func Convertible(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, f := range Formats {
		if ext == f {
			return true
		}
	}
	return false
}

// Read reads a data file and gives every column an Mplus name.
func Read(path string) (*Dataset, error) {
	var ds *Dataset
	var err error
	switch strings.ToLower(filepath.Ext(path)) {
	case ".sav", ".zsav":
		ds, err = readSav(path)
	case ".xlsx", ".xlsm":
		ds, err = readXlsx(path)
	case ".csv", ".tsv", ".txt":
		ds, err = readText(path)
	default:
		return nil, fmt.Errorf("Ninety can't read %s files", filepath.Ext(path))
	}
	if err != nil {
		return nil, err
	}
	applyDeclaredMissing(ds)
	ds.nameVars()
	return ds, nil
}

// applyDeclaredMissing turns values declared missing in the file into NaN.
func applyDeclaredMissing(ds *Dataset) {
	for i, v := range ds.Vars {
		if v.Text || (len(v.MissingCodes) == 0 && len(v.MissingRanges) == 0) {
			continue
		}
		for r, x := range ds.cols[i] {
			if isDeclared(v, x) {
				ds.cols[i][r] = math.NaN()
			}
		}
	}
}

func isDeclared(v Var, x float64) bool {
	for _, m := range v.MissingCodes {
		if x == m {
			return true
		}
	}
	for _, rg := range v.MissingRanges {
		if x >= rg[0] && x <= rg[1] {
			return true
		}
	}
	return false
}

// MarkMissing turns every value equal to code in the numeric columns into NaN.
func (d *Dataset) MarkMissing(code float64) int {
	n := 0
	for c := range d.cols {
		for r, x := range d.cols[c] {
			if x == code {
				d.cols[c][r] = math.NaN()
				n++
			}
		}
	}
	return n
}

// nameVars gives each variable a unique Mplus name of at most 8 characters.
func (d *Dataset) nameVars() {
	used := map[string]bool{}
	for i := range d.Vars {
		n := mplusName(d.Vars[i].Name, i+1)
		base := n
		for k := 2; used[strings.ToUpper(n)]; k++ {
			suf := strconv.Itoa(k)
			if len(base)+len(suf) > 8 {
				n = base[:8-len(suf)] + suf
			} else {
				n = base + suf
			}
		}
		used[strings.ToUpper(n)] = true
		d.Vars[i].Mplus = n
	}
}

// mplusName makes a name Mplus accepts: a letter first, then letters, digits or _,
// at most 8 characters. A long name in parts keeps the start of its first and last
// part (teacher_support becomes teachsup); a long single word is cut at 8.
func mplusName(s string, pos int) string {
	var b strings.Builder
	for _, r := range fold(s) {
		switch {
		case r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'):
			b.WriteRune(r)
		case r == '.' || r == ' ' || r == '-':
			b.WriteRune('_')
		}
	}
	n := strings.Trim(b.String(), "_")
	if n == "" {
		n = "v" + strconv.Itoa(pos)
	}
	if !unicode.IsLetter(rune(n[0])) {
		n = "v" + n
	}
	if reserved[strings.ToUpper(n)] {
		n = "v_" + n
	}
	if len(n) <= 8 {
		return n
	}
	parts := strings.FieldsFunc(n, func(r rune) bool { return r == '_' })
	if joined := strings.Join(parts, ""); len(joined) <= 8 {
		return joined
	}
	if len(parts) == 1 {
		return n[:8]
	}
	last := parts[len(parts)-1]
	mid := ""
	for _, p := range parts[1 : len(parts)-1] {
		mid += p[:1]
	}
	if len(mid) > 2 {
		mid = mid[:2]
	}
	tail := last[:min(3, len(last))]
	head := parts[0][:min(len(parts[0]), 8-len(mid)-len(tail))]
	return head + mid + tail
}

// reserved are words Mplus reads as part of the syntax, so a variable can't be called them.
var reserved = map[string]bool{"BY": true, "ON": true, "WITH": true, "PON": true, "PWITH": true,
	"XWITH": true, "IS": true, "ARE": true, "ALL": true, "AT": true, "IND": true, "VIA": true,
	"MOD": true, "AND": true, "OR": true, "NOT": true, "EQ": true, "NE": true, "GT": true,
	"LT": true, "GE": true, "LE": true}

// Duplicates returns a value that occurs twice in column c, for ID checks.
func (d *Dataset) Duplicates(c int) (float64, bool) {
	seen := make(map[float64]bool, d.Rows)
	for _, x := range d.cols[c] {
		if math.IsNaN(x) {
			continue
		}
		if seen[x] {
			return x, true
		}
		seen[x] = true
	}
	return 0, false
}

// fold replaces accented letters with their plain form (é becomes e).
func fold(s string) string {
	const from = "áàâäãåéèêëíìîïóòôöõúùûüñçÁÀÂÄÃÅÉÈÊËÍÌÎÏÓÒÔÖÕÚÙÛÜÑÇ"
	const to = "aaaaaaeeeeiiiiooooouuuuncAAAAAAEEEEIIIIOOOOOUUUUNC"
	fr, tr := []rune(from), []rune(to)
	m := map[rune]rune{}
	for i := range fr {
		m[fr[i]] = tr[i]
	}
	return strings.Map(func(r rune) rune {
		if x, ok := m[r]; ok {
			return x
		}
		return r
	}, s)
}

// Index returns the column whose Mplus name or file name is name, or -1.
func (d *Dataset) Index(name string) int {
	for i, v := range d.Vars {
		if strings.EqualFold(v.Mplus, name) {
			return i
		}
	}
	for i, v := range d.Vars {
		if strings.EqualFold(v.Name, name) {
			return i
		}
	}
	return -1
}

// WriteDat writes the columns in cols as free-format Mplus data: values separated by
// spaces, "." for missing, no header.
func (d *Dataset) WriteDat(w io.Writer, cols []int) error { return d.WriteDatWith(w, cols, ".") }

// WriteDatWith writes like WriteDat with miss as the missing symbol.
func (d *Dataset) WriteDatWith(w io.Writer, cols []int, miss string) error {
	bw := bufio.NewWriterSize(w, 1<<16)
	buf := make([]byte, 0, 32)
	for r := 0; r < d.Rows; r++ {
		for k, c := range cols {
			if k > 0 {
				bw.WriteByte(' ')
			}
			x := d.cols[c][r]
			if math.IsNaN(x) || math.IsInf(x, 0) {
				bw.WriteString(miss)
				continue
			}
			buf = formatNum(buf[:0], x)
			bw.Write(buf)
		}
		bw.WriteString("\r\n")
	}
	return bw.Flush()
}

// formatNum writes a number without exponent and with at most 10 decimals.
func formatNum(buf []byte, x float64) []byte {
	if x == math.Trunc(x) && math.Abs(x) < 1e15 {
		return strconv.AppendInt(buf, int64(x), 10)
	}
	s := strconv.FormatFloat(x, 'f', 10, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" {
		s = "0"
	}
	return append(buf, s...)
}

// NumericCols returns the indexes of the numeric columns, in file order.
func (d *Dataset) NumericCols() []int {
	var out []int
	for i, v := range d.Vars {
		if !v.Text {
			out = append(out, i)
		}
	}
	return out
}

// HasMissing reports whether any of cols has a missing value.
func (d *Dataset) HasMissing(cols []int) bool {
	for _, c := range cols {
		for _, x := range d.cols[c] {
			if math.IsNaN(x) {
				return true
			}
		}
	}
	return false
}

// Suspect is a value that looks like a missing-data code nobody declared, such as -999.
type Suspect struct {
	Code  float64
	Rows  int      // rows that have it in at least one of the variables
	Vars  []string // Mplus names
	Count int      // cells
}

var candidateCodes = []float64{-9, -99, -999, -9999, -99999, 99, 999, 9999, 99999, -8, -88, -888, 88, 888}

// Suspects finds candidate missing codes in cols: values from the usual list that sit
// far outside the range of the other values in their column.
func (d *Dataset) Suspects(cols []int) []Suspect {
	found := map[float64]*Suspect{}
	rowsWith := map[float64]map[int]bool{}
	for _, c := range cols {
		vals := d.cols[c]
		if vals == nil {
			continue
		}
		for _, code := range candidateCodes {
			n := 0
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, x := range vals {
				switch {
				case math.IsNaN(x):
				case x == code:
					n++
				default:
					lo, hi = math.Min(lo, x), math.Max(hi, x)
				}
			}
			if n == 0 || math.IsInf(lo, 1) {
				continue
			}
			span := math.Max(hi-lo, 1)
			outside := (code < 0 && lo >= 0) ||
				(code > hi && hi > 0 && code >= 9*hi) ||
				(code < lo && lo-code > 2*span) || (code > hi && code-hi > 2*span)
			if !outside {
				continue
			}
			s := found[code]
			if s == nil {
				s = &Suspect{Code: code}
				found[code] = s
				rowsWith[code] = map[int]bool{}
			}
			s.Vars = append(s.Vars, d.Vars[c].Mplus)
			s.Count += n
			for r, x := range vals {
				if x == code {
					rowsWith[code][r] = true
				}
			}
		}
	}
	var out []Suspect
	for code, s := range found {
		s.Rows = len(rowsWith[code])
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out
}

// Stat returns the file's size and modification time, which decide whether a cached
// conversion is still current.
func Stat(path string) (size int64, mtime int64, err error) {
	fi, err := os.Stat(path)
	if err != nil {
		return 0, 0, err
	}
	return fi.Size(), fi.ModTime().UnixNano(), nil
}
