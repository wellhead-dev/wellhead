//go:build js && wasm

// Command wellhead-web is the terminal on wellhead.dev: the wellhead commands in the browser.
package main

import (
	"context"
	"encoding/json"
	"strings"
	"syscall/js"
	"time"

	"github.com/wellhead-dev/wellhead/internal/playground"
	"github.com/wellhead-dev/wellhead/internal/prompt"
)

var version = "dev"

type page struct{ js.Value }

func (p page) Write(b []byte) (int, error) {
	p.Call("write", string(b))
	return len(b), nil
}

func (p page) ask(label string, hidden bool) (string, error) {
	answer := make(chan js.Value, 1)
	done := js.FuncOf(func(_ js.Value, args []js.Value) any {
		answer <- args[0]
		return nil
	})
	defer done.Release()
	p.Call("ask", label, hidden).Call("then", done)
	v := <-answer
	if v.Type() != js.TypeString {
		return "", prompt.ErrCancelled
	}
	return v.String(), nil
}

func (p page) Secret(label string) (string, error) { return p.ask(label+" (hidden): ", true) }

func (p page) Line(label string) (string, error) { return p.ask(label+": ", false) }

func (p page) Confirm(question string) (bool, error) {
	s, err := p.ask(question+" [y/N]: ", false)
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "y" || s == "yes", err
}

func main() {
	p := page{js.Global().Get("wellheadPage")}
	session, err := playground.New(version, p, p, time.Now)
	if err != nil {
		p.Call("failed", err.Error())
		return
	}
	state := func() string {
		b, _ := json.Marshal(session.State())
		return string(b)
	}
	lines := make(chan string)
	p.Set("run", js.FuncOf(func(_ js.Value, args []js.Value) any {
		line := args[0].String()
		go func() { lines <- line }()
		return nil
	}))
	p.Call("ready", state())
	for line := range lines {
		code := session.Run(context.Background(), line)
		p.Call("finished", code, state())
	}
}
