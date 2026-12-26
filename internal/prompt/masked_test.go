package prompt

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func screen(s string) string {
	var line []rune
	at := 0
	for _, r := range s {
		if r == '\b' {
			at--
			continue
		}
		line = append(line[:at], append([]rune{r}, line[min(at+1, len(line)):]...)...)
		at++
	}
	return strings.TrimRight(string(line), " ")
}

func TestReadMasked(t *testing.T) {
	settled := strings.Repeat(dot, settledDots)
	long := strings.Repeat("k", 5000)
	for name, c := range map[string]struct {
		keys, value, screen string
		limit               int
		err                 error
	}{
		"short":                 {keys: "abc\r", value: "abc", screen: settled, limit: maxDots},
		"longer than the line":  {keys: long + "\r", value: long, screen: settled, limit: maxDots},
		"line feed":             {keys: "abc\n", value: "abc", screen: settled, limit: maxDots},
		"empty":                 {keys: "\r", limit: maxDots},
		"backspace":             {keys: "abx\x7fc\r", value: "abc", screen: settled, limit: maxDots},
		"backspace on nothing":  {keys: "\x7f\x08a\r", value: "a", screen: settled, limit: maxDots},
		"backspace on a rune":   {keys: "aé\x7fb\r", value: "ab", screen: settled, limit: maxDots},
		"ctrl+u":                {keys: "wrong\x15right\r", value: "right", screen: settled, limit: maxDots},
		"cleared to empty":      {keys: "wrong\x15\r", limit: maxDots},
		"arrow and delete keys": {keys: "a\x1b[Db\x1bOC\x1b[3~c\r", value: "abc", screen: settled, limit: maxDots},
		"escape alone":          {keys: "a\x1bb\r", value: "ab", screen: settled, limit: maxDots},
		"tab in a value":        {keys: "a\tb\r", value: "a\tb", screen: settled, limit: maxDots},
		"no room for dots":      {keys: "abc\r", value: "abc"},
		"ctrl+c":                {keys: "abc\x03", limit: maxDots, err: ErrCancelled},
		"ctrl+d on nothing":     {keys: "\x04", limit: maxDots, err: ErrCancelled},
		"ctrl+d in a value":     {keys: "ab\x04c\r", value: "abc", screen: settled, limit: maxDots},
		"terminal goes away":    {keys: "abc", limit: maxDots, err: ErrCancelled},
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			v, err := readMasked(strings.NewReader(c.keys), &out, c.limit)
			if v != c.value || !errors.Is(err, c.err) {
				t.Errorf("read %q, %v; want %q, %v", v, err, c.value, c.err)
			}
			if got := screen(out.String()); got != c.screen {
				t.Errorf("screen shows %q, want %q", got, c.screen)
			}
		})
	}
}

func TestDotsFollowTheValueUpToTheLimit(t *testing.T) {
	var out strings.Builder
	d := &dots{out: &out, limit: 5}
	for _, step := range []struct{ show, want int }{{1, 1}, {3, 3}, {9, 5}, {7, 5}, {2, 2}, {0, 0}} {
		d.show(step.show)
		if got := screen(out.String()); got != strings.Repeat(dot, step.want) {
			t.Errorf("for %d characters the screen shows %q, want %d dots", step.show, got, step.want)
		}
	}
}

func TestReadMaskedLeavesTheNextLineAlone(t *testing.T) {
	in := strings.NewReader("one\rtwo\r")
	for _, want := range []string{"one", "two"} {
		if v, err := readMasked(in, &strings.Builder{}, maxDots); v != want || err != nil {
			t.Fatalf("read %q, %v; want %q", v, err, want)
		}
	}
}

func TestSecretReadsLinesFromAPipe(t *testing.T) {
	file := filepath.Join(t.TempDir(), "in")
	if err := os.WriteFile(file, []byte("one\ntwo"), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	var out strings.Builder
	p := &Terminal{In: in, Out: &out}
	for _, want := range []string{"one", "two"} {
		if v, err := p.Secret("key"); v != want || err != nil {
			t.Fatalf("read %q, %v; want %q", v, err, want)
		}
	}
	if _, err := p.Secret("key"); !errors.Is(err, ErrCancelled) {
		t.Fatalf("at the end: %v", err)
	}
	if strings.Contains(out.String(), dot) {
		t.Errorf("dots without a terminal: %q", out.String())
	}
}
