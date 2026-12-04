//go:build js && wasm

// The browser build: window.ninetyTidy(text) returns {text, changes, problems}.
package main

import (
	"syscall/js"

	"github.com/ArneBouten/ninety/tidy"
)

func main() {
	js.Global().Set("ninetyTidy", js.FuncOf(func(this js.Value, args []js.Value) any {
		r := tidy.Tidy(args[0].String(), tidy.Options{})
		changes := make([]any, len(r.Changes))
		for i, c := range r.Changes {
			changes[i] = c
		}
		problems := make([]any, len(r.Problems))
		for i, p := range r.Problems {
			problems[i] = map[string]any{"level": p.Level.String(), "line": p.Line, "msg": p.Msg}
		}
		return map[string]any{"text": r.Text, "changed": r.Changed, "changes": changes, "problems": problems}
	}))
	js.Global().Call("dispatchEvent", js.Global().Get("Event").New("ninety-ready"))
	select {}
}
