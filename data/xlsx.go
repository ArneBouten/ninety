package data

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

// readXlsx reads the active sheet of an Excel workbook, with the same rules as a CSV
// file: a header row or none, the usual spellings of missing values, text columns
// left out. Dates come through as Excel's day numbers.
func readXlsx(path string) (*Dataset, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("the workbook can't be opened: %v", err)
	}
	defer f.Close()
	sheet := f.GetSheetName(f.GetActiveSheetIndex())
	if sheet == "" {
		list := f.GetSheetList()
		if len(list) == 0 {
			return nil, fmt.Errorf("the workbook has no sheets")
		}
		sheet = list[0]
	}
	rows, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, fmt.Errorf("the sheet %q can't be read: %v", sheet, err)
	}
	clean := rows[:0]
	for _, r := range rows {
		for _, c := range r {
			if strings.TrimSpace(c) != "" {
				clean = append(clean, r)
				break
			}
		}
	}
	rows = clean
	if len(rows) == 0 {
		return nil, fmt.Errorf("the sheet %q is empty", sheet)
	}
	width := 0
	for _, r := range rows {
		width = max(width, len(r))
	}
	ds := &Dataset{Source: path}
	if len(f.GetSheetList()) > 1 {
		ds.Notes = append(ds.Notes, fmt.Sprintf("Read the sheet %q.", sheet))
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
	ds.Rows = len(rows)
	ds.Vars = make([]Var, width)
	ds.cols = make([][]float64, width)
	for c := 0; c < width; c++ {
		n := strings.TrimSpace(names[c])
		if n == "" {
			n = fmt.Sprintf("v%d", c+1)
		}
		ds.Vars[c].Name = n
		col := make([]float64, len(rows))
		for r, row := range rows {
			tok := ""
			if c < len(row) {
				tok = row[c]
			}
			x, ok, _ := parseNumber(tok, '.', ',')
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
	return ds, nil
}
