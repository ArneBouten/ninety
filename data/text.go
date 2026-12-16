package data

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// readText reads CSV, TSV and text files: any common separator, a header row or none,
// decimal commas, thousands separators, the usual spellings of missing values, and the
// unnamed row-number column R's write.csv adds.
func readText(path string) (*Dataset, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := decodeText(raw)
	lines := splitLines(text)
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("the file is empty")
	}
	sep := sniffSeparator(lines)
	rows, err := splitRows(lines, sep)
	if err != nil {
		return nil, err
	}
	ds := &Dataset{Source: path}
	switch sep {
	case ';':
		ds.Notes = append(ds.Notes, "Read with semicolons between values.")
	case '\t':
		ds.Notes = append(ds.Notes, "Read with tabs between values.")
	}

	// Drop rows that hold only separators (Excel's trailing ",,,," rows).
	clean := rows[:0]
	for _, r := range rows {
		empty := true
		for _, f := range r {
			if strings.TrimSpace(f) != "" {
				empty = false
				break
			}
		}
		if !empty {
			clean = append(clean, r)
		}
	}
	rows = clean
	if len(rows) == 0 {
		return nil, fmt.Errorf("the file has no values")
	}

	width := 0
	for _, r := range rows {
		width = max(width, len(r))
	}
	header := isHeader(rows)
	var names []string
	if header {
		names = rows[0]
		rows = rows[1:]
	}
	for len(names) < width {
		names = append(names, "")
	}
	for i := range names {
		names[i] = strings.TrimSpace(names[i])
		if names[i] == "" {
			names[i] = fmt.Sprintf("v%d", i+1)
		}
	}
	for i, r := range rows {
		if len(r) != width && len(r) != 0 {
			return nil, fmt.Errorf("row %d has %d values where the other rows have %d", i+1+boolInt(header), len(r), width)
		}
	}

	dec := decimalStyle(rows, sep)
	if dec == ',' {
		ds.Notes = append(ds.Notes, "Read decimal commas as decimal points.")
	}
	ds.Rows = len(rows)
	ds.Vars = make([]Var, width)
	ds.cols = make([][]float64, width)
	thousands := false
	for c := 0; c < width; c++ {
		ds.Vars[c].Name = names[c]
		col := make([]float64, len(rows))
		for r, row := range rows {
			tok := ""
			if c < len(row) {
				tok = strings.TrimSpace(row[c])
			}
			x, ok, th := parseNumber(tok, dec, sep)
			thousands = thousands || th
			if !ok {
				if !ds.Vars[c].Text {
					ds.Vars[c].Text = true
					ds.Vars[c].TextExample = tok
					ds.Vars[c].TextRow = r + 1 + boolInt(header)
				}
				continue
			}
			col[r] = x
		}
		if !ds.Vars[c].Text {
			ds.cols[c] = col
		}
	}
	if thousands {
		ds.Notes = append(ds.Notes, "Removed thousands separators.")
	}
	// R's write.csv: an unnamed first column holding 1, 2, 3, ...
	if header && width > 1 && strings.TrimSpace(rows0(header, lines, sep)) == "" && isRowNumbers(ds.cols[0]) {
		ds.Vars = ds.Vars[1:]
		ds.cols = ds.cols[1:]
		ds.Notes = append(ds.Notes, "Left out the unnamed first column of row numbers (written by R).")
	}
	return ds, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// rows0 returns the first header field as written in the file.
func rows0(header bool, lines []string, sep rune) string {
	if !header {
		return "x"
	}
	r, err := splitRows(lines[:1], sep)
	if err != nil || len(r) == 0 || len(r[0]) == 0 {
		return "x"
	}
	return r[0][0]
}

func isRowNumbers(col []float64) bool {
	if len(col) == 0 {
		return false
	}
	for i, x := range col {
		if x != float64(i+1) {
			return false
		}
	}
	return true
}

func decodeText(raw []byte) string {
	switch {
	case bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}):
		return string(raw[3:])
	case bytes.HasPrefix(raw, []byte{0xFF, 0xFE}), bytes.HasPrefix(raw, []byte{0xFE, 0xFF}):
		be := raw[0] == 0xFE
		u := make([]uint16, (len(raw)-2)/2)
		for i := range u {
			a, b := raw[2+2*i], raw[3+2*i]
			if be {
				u[i] = uint16(a)<<8 | uint16(b)
			} else {
				u[i] = uint16(b)<<8 | uint16(a)
			}
		}
		return string(utf16.Decode(u))
	case utf8.Valid(raw):
		return string(raw)
	}
	s, err := charmap.Windows1252.NewDecoder().Bytes(raw)
	if err != nil {
		return string(raw)
	}
	return string(s)
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Split(s, "\n")
}

// sniffSeparator picks the separator that splits the first lines into the same number
// of fields; 0 means runs of spaces.
func sniffSeparator(lines []string) rune {
	sample := lines
	if len(sample) > 50 {
		sample = sample[:50]
	}
	best, bestScore := rune(0), 0
	for _, sep := range []rune{'\t', ';', ',', '|'} {
		counts := map[int]int{}
		for _, l := range sample {
			if strings.TrimSpace(l) == "" {
				continue
			}
			counts[countOutsideQuotes(l, sep)]++
		}
		top, topN := 0, 0
		for c, n := range counts {
			if n > topN || (n == topN && c > top) {
				top, topN = c, n
			}
		}
		if top == 0 {
			continue
		}
		score := topN*1000 + top
		if score > bestScore {
			best, bestScore = sep, score
		}
	}
	return best
}

func countOutsideQuotes(l string, sep rune) int {
	n, q := 0, false
	for _, r := range l {
		switch {
		case r == '"':
			q = !q
		case r == sep && !q:
			n++
		}
	}
	return n
}

func splitRows(lines []string, sep rune) ([][]string, error) {
	if sep == 0 {
		out := make([][]string, 0, len(lines))
		for _, l := range lines {
			out = append(out, strings.Fields(l))
		}
		return out, nil
	}
	r := csv.NewReader(strings.NewReader(strings.Join(lines, "\n")))
	r.Comma = sep
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = sep != '\t'
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("the file can't be split into values: %v", err)
	}
	return rows, nil
}

var missingTokens = map[string]bool{
	"": true, ".": true, "na": true, "n/a": true, "#n/a": true, "nan": true, "null": true,
	"#null!": true, "-": true, "missing": true, "none": true, "*": true,
}

// isHeader reports whether the first row holds names: some field in it isn't a number,
// while most fields of the next rows are.
func isHeader(rows [][]string) bool {
	if len(rows) < 2 {
		return false
	}
	nonNum := 0
	for _, f := range rows[0] {
		t := strings.ToLower(strings.TrimSpace(f))
		if missingTokens[t] {
			continue
		}
		if _, ok, _ := parseNumber(t, '.', 0); !ok {
			if _, ok2, _ := parseNumber(t, ',', 0); !ok2 {
				nonNum++
			}
		}
	}
	return nonNum > 0
}

var (
	reCommaDec  = regexp.MustCompile(`^-?\d*,\d+$`)
	rePointDec  = regexp.MustCompile(`^-?\d*\.\d+$`)
	reThouPoint = regexp.MustCompile(`^-?\d{1,3}(\.\d{3})+(,\d+)?$`)
	reThouComma = regexp.MustCompile(`^-?\d{1,3}(,\d{3})+(\.\d+)?$`)
)

// decimalStyle decides whether numbers use a decimal comma. A comma can only be
// a decimal mark when it isn't the separator.
func decimalStyle(rows [][]string, sep rune) rune {
	if sep == ',' {
		return '.'
	}
	comma, point := 0, 0
	for i, r := range rows {
		if i > 2000 {
			break
		}
		for _, f := range r {
			f = strings.TrimSpace(f)
			switch {
			case reCommaDec.MatchString(f):
				comma++
			case rePointDec.MatchString(f):
				point++
			}
		}
	}
	if comma > 0 && point == 0 {
		return ','
	}
	return '.'
}

// parseNumber reads one value. ok is false for text; missing spellings give NaN.
func parseNumber(tok string, dec rune, sep rune) (x float64, ok bool, thousands bool) {
	t := strings.TrimSpace(strings.Trim(strings.TrimSpace(tok), `"`))
	l := strings.ToLower(t)
	if missingTokens[l] {
		return math.NaN(), true, false
	}
	switch l {
	case "true":
		return 1, true, false
	case "false":
		return 0, true, false
	}
	t = strings.ReplaceAll(t, " ", "")
	t = strings.ReplaceAll(t, "−", "-")
	if dec == ',' {
		if reThouPoint.MatchString(t) {
			t = strings.ReplaceAll(t, ".", "")
			thousands = true
		}
		t = strings.Replace(t, ",", ".", 1)
	} else if sep != ',' && reThouComma.MatchString(t) {
		t = strings.ReplaceAll(t, ",", "")
		thousands = true
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsInf(v, 0) {
		return 0, false, false
	}
	if math.IsNaN(v) {
		return math.NaN(), true, false
	}
	return v, true, thousands
}
