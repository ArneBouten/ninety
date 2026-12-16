package prep

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Export writes a folder next to the input that runs in plain Mplus without Ninety:
// the full input, the data as Mplus data (only the variables the model uses, or all),
// and a codebook. It returns the folder.
func Export(path, src string, onlyUsed bool) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(abs)
	base := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
	out := filepath.Join(dir, base+" export")
	_, statErr := os.Stat(out)
	created := os.IsNotExist(statErr)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", err
	}
	// A failed export leaves no half-made folder behind.
	fail := func(err error) (string, error) {
		if created {
			os.RemoveAll(out)
		}
		return "", err
	}
	res := &Result{Input: abs}
	text, err := build(res, dir, src, buildOpts{export: out, subset: onlyUsed})
	if err != nil {
		return fail(err)
	}
	if res.Errors() > 0 {
		return fail(fmt.Errorf("%s", res.Problems[0].Msg))
	}
	if err := writeInput(filepath.Join(out, base+".inp"), text); err != nil {
		return "", err
	}
	if res.Data != nil && res.Data.Converted {
		if err := os.WriteFile(filepath.Join(out, "codebook.txt"), []byte(codebook(res.Data, onlyUsed)), 0o644); err != nil {
			return "", err
		}
	}
	return out, nil
}

func codebook(d *DataInfo, onlyUsed bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Codebook for %s (%d rows), converted from %s\r\n\r\n", strings.TrimSuffix(d.Name, filepath.Ext(d.Name))+".dat", d.Rows, d.Name)
	for _, v := range d.Vars {
		if v.Text || (onlyUsed && !v.Used) {
			continue
		}
		fmt.Fprintf(&b, "%-9s %s", v.Name, v.Label)
		if v.Original != "" {
			fmt.Fprintf(&b, "  [%s in %s]", v.Original, d.Name)
		}
		b.WriteString("\r\n")
		vl := append(v.ValueLabels[:0:0], v.ValueLabels...)
		sort.Slice(vl, func(i, j int) bool { return vl[i].Value < vl[j].Value })
		for _, l := range vl {
			fmt.Fprintf(&b, "          %s = %s\r\n", codeKey(l.Value), l.Label)
		}
	}
	b.WriteString("\r\nMissing values are written as a period (MISSING = .).\r\n")
	return b.String()
}
