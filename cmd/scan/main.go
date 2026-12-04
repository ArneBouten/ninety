package main

import (
	"fmt"
	"github.com/ArneBouten/ninety/tidy"
	"os"
	"path/filepath"
)

func main() {
	files, _ := filepath.Glob(os.Args[1])
	for _, f := range files {
		b, _ := os.ReadFile(f)
		r := tidy.Tidy(string(b), tidy.Options{Dir: filepath.Dir(f), ReadHead: func(p string) ([]byte, error) { return os.ReadFile(p) }})
		if len(r.Changes) == 0 && len(r.Problems) == 0 {
			continue
		}
		fmt.Println("##", filepath.Base(f))
		for _, c := range r.Changes {
			fmt.Println("  +", c)
		}
		for _, p := range r.Problems {
			fmt.Printf("  %s L%d: %s\n", p.Level, p.Line, p.Msg)
		}
		r2 := tidy.Tidy(r.Text, tidy.Options{})
		if r2.Text != r.Text {
			fmt.Println("  !! NOT IDEMPOTENT")
		}
	}
}
