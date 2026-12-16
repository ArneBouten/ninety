// Command ugcheck runs the Mplus User's Guide examples twice: once as Muthén & Muthén
// wrote them, and once the Ninety way, from a CSV file with a header and an input
// without NAMES, USEVARIABLES and MISSING. It compares the two outputs.
//
//	go run ./tools/ugcheck -examples DIR [-mplus PATH] [-only ex9.1] [-jobs 6]
//
// DIR holds the examples and their Monte Carlo counterparts, which generate the data.
// The examples are Muthén & Muthén's files and are not part of this repository.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ArneBouten/ninety/prep"
	"github.com/ArneBouten/ninety/tidy"
)

type result struct {
	name, status, detail string
}

func main() {
	exDir := flag.String("examples", os.Getenv("NINETY_EXAMPLES"), "folder with the examples")
	mplus := flag.String("mplus", `C:\Program Files\Mplus\Mplus.exe`, "Mplus program")
	only := flag.String("only", "", "run only these examples, comma-separated (ex9.20,ex11.1)")
	limit := flag.Duration("timeout", 3*time.Minute, "longest one Mplus run may take")
	jobs := flag.Int("jobs", 6, "examples run at the same time")
	work := flag.String("work", filepath.Join(os.TempDir(), "ninety-ugcheck"), "work folder")
	flag.Parse()
	runLimit = *limit

	mcs, _ := filepath.Glob(filepath.Join(*exDir, "*mcex*.inp"))
	sort.Strings(mcs)
	var mu sync.Mutex
	var results []result
	sem := make(chan bool, *jobs)
	var wg sync.WaitGroup
	for _, mc := range mcs {
		name := strings.TrimSuffix(regexp.MustCompile(`mcex(.*)\.inp$`).FindStringSubmatch(filepath.Base(mc))[1], "")
		if *only != "" && !slices.Contains(strings.Split(*only, ","), "ex"+name) {
			continue
		}
		ex := filepath.Join(*exDir, "User's_Guide_Examples_ex"+name+".inp")
		if _, err := os.Stat(ex); err != nil {
			continue
		}
		wg.Add(1)
		sem <- true
		go func(name, mc, ex string) {
			defer wg.Done()
			defer func() { <-sem }()
			r := check(name, mc, ex, *mplus, filepath.Join(*work, "ex"+name))
			mu.Lock()
			results = append(results, r)
			fmt.Printf("%-10s %-8s %s\n", "ex"+r.name, r.status, r.detail)
			mu.Unlock()
		}(name, mc, ex)
	}
	wg.Wait()
	counts := map[string]int{}
	for _, r := range results {
		counts[r.status]++
	}
	fmt.Printf("\n%d examples: %d same, %d different, %d skipped, %d failed\n", len(results), counts["same"], counts["DIFF"], counts["skip"], counts["FAIL"])
}

var (
	reSave   = regexp.MustCompile(`(?is)\bSAVE\s*=\s*([^;\s]+)\s*;`)
	reFile   = regexp.MustCompile(`(?is)\bFILE\s*(?:=|IS)\s*"?([^;"]+?)"?\s*;`)
	reNames  = regexp.MustCompile(`(?is)\bNAMES\s*(?:=|ARE|IS)\s*([^;]*);`)
	reUsev   = regexp.MustCompile(`(?is)\bUSEV(?:ARIABLES)?\s*(?:=|ARE|IS)\s*[^;]*;`)
	reMiss   = regexp.MustCompile(`(?is)\bMISSING\s*(?:=|ARE|IS)\s*([^;]*);`)
	reAllMis = regexp.MustCompile(`(?i)^\s*(?:ALL\s*\(\s*(-?[0-9.]+)\s*\)|([.*]))\s*$`)
	reLL     = regexp.MustCompile(`H0 Value\s+(-?[0-9.]+)`)
	reChi    = regexp.MustCompile(`Chi-Square Test of Model Fit\s+Value\s+([0-9.]+)`)
	rePar    = regexp.MustCompile(`Number of Free Parameters\s+(\d+)`)
	reObs    = regexp.MustCompile(`Number of observations\s+(\d+)`)
)

func check(name, mc, ex, mplus, dir string) result {
	r := result{name: name}
	os.RemoveAll(dir)
	os.MkdirAll(dir, 0o755)
	exText := read(ex)
	if regexp.MustCompile(`(?i)\bTYPE\s*=\s*IMPUTATION|\bFORMAT\s*(=|IS)|DATA\s+(WIDETOLONG|LONGTOWIDE)|\bFILE\s*(=|IS)[^;]*\*`).MatchString(exText) {
		return result{name, "skip", "imputation, fixed format or file list"}
	}
	m := reFile.FindStringSubmatch(exText)
	if m == nil {
		return result{name, "skip", "no data file"}
	}
	dat := strings.TrimSpace(m[1])

	// 1. Generate the data with the Monte Carlo counterpart.
	write(filepath.Join(dir, "mc.inp"), read(mc))
	runMplus(mplus, dir, "mc.inp", "mc.out")
	if _, err := os.Stat(filepath.Join(dir, dat)); err != nil {
		return result{name, "skip", "Monte Carlo run wrote no " + dat}
	}

	// 2. The original input.
	write(filepath.Join(dir, "orig.inp"), exText)
	runMplus(mplus, dir, "orig.inp", "orig.out")
	base := read(filepath.Join(dir, "orig.out"))
	if strings.Contains(base, "*** ERROR") {
		return result{name, "skip", "the original input fails in this Mplus"}
	}

	// 3. The Ninety way: CSV with a header, no NAMES, MISSING or USEVARIABLES.
	nm := reNames.FindStringSubmatch(exText)
	if nm == nil {
		return result{name, "skip", "no NAMES"}
	}
	names := expand(nm[1])
	miss := ""
	if mm := reMiss.FindStringSubmatch(exText); mm != nil {
		am := reAllMis.FindStringSubmatch(mm[1])
		if am == nil {
			return result{name, "skip", "variable-specific missing codes"}
		}
		miss = am[1] + am[2]
	}
	if err := toCSV(filepath.Join(dir, dat), filepath.Join(dir, "data.csv"), names, miss); err != nil {
		return result{name, "skip", err.Error()}
	}
	// Remove NAMES, MISSING and (when Ninety can write it) USEVARIABLES from VARIABLE only.
	vs, ve := variableSection(exText)
	sec := exText[vs:ve]
	sec = reNames.ReplaceAllString(sec, "")
	sec = reMiss.ReplaceAllString(sec, "")
	if tidy.Inspect(reUsev.ReplaceAllString(exText, "")).Manual == "" {
		sec = reUsev.ReplaceAllString(sec, "")
	}
	short := exText[:vs] + sec + exText[ve:]
	short = strings.Replace(short, m[0], "FILE = data.csv;", 1)
	write(filepath.Join(dir, "ninety.inp"), short)
	res, err := prep.Prepare(filepath.Join(dir, "ninety.inp"), short)
	if err != nil {
		return result{name, "FAIL", "prepare: " + err.Error()}
	}
	if res.Errors() > 0 {
		return result{name, "FAIL", "Ninety: " + res.Problems[0].Msg}
	}
	if len(res.Questions) > 0 {
		for _, q := range res.Questions {
			var m float64
			_, err := fmt.Sscan(miss, &m)
			prep.Answer(filepath.Join(dir, "ninety.inp"), q.DataFile, q.Code, err == nil && m == q.Code)
		}
		res, _ = prep.Prepare(filepath.Join(dir, "ninety.inp"), short)
	}
	rel, _ := filepath.Rel(dir, res.FullPath)
	runMplus(mplus, dir, rel, "ninety.out")
	got := read(filepath.Join(dir, "ninety.out"))
	if strings.Contains(got, "*** ERROR") {
		i := strings.Index(got, "*** ERROR")
		return result{name, "FAIL", "Mplus: " + oneLine(got[i:min(len(got), i+200)])}
	}
	var diffs []string
	for _, re := range []*regexp.Regexp{reObs, rePar, reLL, reChi} {
		a, b := first(re, base), first(re, got)
		if a != b {
			diffs = append(diffs, fmt.Sprintf("%s %s vs %s", strings.Fields(re.String())[0], a, b))
		}
	}
	if len(diffs) > 0 {
		return result{name, "DIFF", strings.Join(diffs, "; ")}
	}
	r.status, r.detail = "same", fmt.Sprintf("N %s, parameters %s, loglik %s", first(reObs, got), first(rePar, got), first(reLL, got))
	return r
}

var reHeader = regexp.MustCompile(`(?im)^\s*(TITLE|DATA|VARIABLE|DEFINE|ANALYSIS|MODEL|OUTPUT|SAVEDATA|PLOT|MONTECARLO)\b[^:;\n]*:`)

// variableSection returns the byte range of the VARIABLE command.
func variableSection(text string) (int, int) {
	locs := reHeader.FindAllStringSubmatchIndex(text, -1)
	for i, l := range locs {
		if strings.EqualFold(text[l[2]:l[3]], "VARIABLE") {
			end := len(text)
			if i+1 < len(locs) {
				end = locs[i+1][0]
			}
			return l[0], end
		}
	}
	return 0, 0
}

func expand(list string) []string {
	var out []string
	for _, t := range strings.Fields(list) {
		if a, b, ok := strings.Cut(t, "-"); ok {
			ma := regexp.MustCompile(`^(.*?)(\d+)$`).FindStringSubmatch(a)
			mb := regexp.MustCompile(`^(.*?)(\d+)$`).FindStringSubmatch(b)
			if ma != nil && mb != nil && strings.EqualFold(ma[1], mb[1]) {
				var x, y int
				fmt.Sscan(ma[2], &x)
				fmt.Sscan(mb[2], &y)
				for k := x; k <= y; k++ {
					out = append(out, fmt.Sprintf("%s%d", ma[1], k))
				}
				continue
			}
		}
		out = append(out, t)
	}
	return out
}

func toCSV(datPath, csvPath string, names []string, miss string) error {
	raw := read(datPath)
	var b strings.Builder
	b.WriteString(strings.Join(names, ",") + "\n")
	for _, l := range strings.Split(strings.ReplaceAll(raw, "\r", ""), "\n") {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		if len(f) != len(names) {
			return fmt.Errorf("data rows have %d values, NAMES has %d", len(f), len(names))
		}
		var mv float64
		hasMiss := miss != "" && miss != "*" && miss != "."
		if hasMiss {
			fmt.Sscan(miss, &mv)
		}
		for i, v := range f {
			var x float64
			_, err := fmt.Sscan(v, &x)
			if v == "*" || v == "." || (hasMiss && err == nil && x == mv) {
				f[i] = "NA"
			}
		}
		b.WriteString(strings.Join(f, ",") + "\n")
	}
	return os.WriteFile(csvPath, []byte(b.String()), 0o644)
}

var runLimit = 3 * time.Minute

func runMplus(exe, dir, inp, out string) {
	cmd := exec.Command(exe, inp, out)
	cmd.Dir = dir
	done := make(chan bool)
	go func() { cmd.Run(); close(done) }()
	select {
	case <-done:
	case <-time.After(runLimit):
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
	}
}

func first(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return "-"
}

func read(p string) string {
	b, _ := os.ReadFile(p)
	return string(b)
}

func write(p, s string) { os.WriteFile(p, []byte(s), 0o644) }

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
