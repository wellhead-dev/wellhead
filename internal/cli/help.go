package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/wellhead-dev/wellhead/internal/redact"
)

const helpWidth = 90

// parse reads the flags. When done is true the command stops there with code: help was asked, or a flag is wrong.
func parse(fs *flag.FlagSet, args []string, d Deps) (code int, done bool) {
	err := fs.Parse(args)
	switch {
	case err == nil:
		return 0, false
	case errors.Is(err, flag.ErrHelp):
		commandHelp(d.Stdout, fs, style(d.Color))
		return 0, true
	}
	_, _ = fmt.Fprintf(d.Stderr, "wellhead %s: %v\nwellhead help %s lists its flags\n", fs.Name(), err, fs.Name())
	return 2, true
}

func help(ctx context.Context, args []string, d Deps) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(d.Stdout, usage)
		return 0
	}
	if !slices.ContainsFunc(commands, func(c command) bool { return c.name == args[0] }) {
		return unknown(args[0], d)
	}
	code, _ := run(ctx, args[0], []string{"--help"}, d, &redact.Set{})
	return code
}

func unknown(name string, d Deps) int {
	_, _ = fmt.Fprintf(d.Stderr, "wellhead: unknown command %q", name)
	if c := closest(name); c != "" {
		_, _ = fmt.Fprintf(d.Stderr, "; did you mean %s?", c)
	}
	_, _ = fmt.Fprintln(d.Stderr, "\nwellhead help lists the commands")
	return 2
}

func commandHelp(w io.Writer, fs *flag.FlagSet, s style) {
	line := func(format string, a ...any) { _, _ = fmt.Fprintf(w, format+"\n", a...) }
	for _, c := range commands {
		if c.name != fs.Name() {
			continue
		}
		line("%s\n\n%s", c.summary, s.bold("Examples"))
		for _, e := range c.examples {
			line("  %s", e)
		}
	}
	line("\n%s\n%s\n%s", s.bold("Usage"), synopsis(fs.Name()), s.bold("Flags"))
	fs.VisitAll(func(f *flag.Flag) {
		value, text := flag.UnquoteUsage(f)
		dashes := "--"
		if len(f.Name) == 1 {
			dashes = "-"
		}
		if value != "" {
			value = " " + strings.ToUpper(value)
		}
		line("  %s%s", s.bold(dashes+f.Name), value)
		if f.DefValue != "" && f.DefValue != "false" {
			text += " (default " + f.DefValue + ")"
		}
		for _, l := range wrap(text, helpWidth-6) {
			line("      %s", l)
		}
	})
	line("\n%s", s.dim("https://github.com/wellhead-dev/wellhead/blob/main/docs/commands.md#wellhead-"+fs.Name()))
}

func synopsis(name string) string {
	var b strings.Builder
	in := false
	for l := range strings.Lines(usage) {
		if strings.HasPrefix(l, "  wellhead ") {
			in = strings.HasPrefix(l, "  wellhead "+name+" ")
		} else if !strings.HasPrefix(l, "    ") {
			in = false
		}
		if in {
			b.WriteString(l)
		}
	}
	return b.String()
}

func wrap(text string, width int) []string {
	var lines []string
	current := ""
	for _, word := range strings.Fields(text) {
		if current != "" && len(current)+1+len(word) > width {
			lines = append(lines, current)
			current = ""
		}
		if current != "" {
			current += " "
		}
		current += word
	}
	return append(lines, current)
}
