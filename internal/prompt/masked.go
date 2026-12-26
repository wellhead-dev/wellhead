package prompt

import (
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"
)

const (
	dot         = "•"
	maxDots     = 32
	settledDots = 8
)

const (
	keyCtrlC     = 0x03
	keyCtrlD     = 0x04
	keyBackspace = 0x08
	keyTab       = 0x09
	keyCtrlU     = 0x15
	keyCtrlW     = 0x17
	keyEscape    = 0x1b
	keyDelete    = 0x7f
)

type dots struct {
	out   io.Writer
	limit int
	shown int
}

func (d *dots) show(n int) {
	n = min(n, d.limit)
	switch {
	case n > d.shown:
		_, _ = io.WriteString(d.out, strings.Repeat(dot, n-d.shown))
	case n < d.shown:
		_, _ = io.WriteString(d.out, strings.Repeat("\b \b", d.shown-n))
	}
	d.shown = n
}

// readMasked reads one value from a terminal in raw mode and shows at most limit dots for it. Once the value
// is in, the number of dots is the same for every length.
func readMasked(in io.Reader, out io.Writer, limit int) (string, error) {
	d := &dots{out: out, limit: limit}
	var value []byte
	var escape, sequence bool
	key := make([]byte, 1)
	for {
		if _, err := io.ReadFull(in, key); err != nil {
			d.show(0)
			return "", ErrCancelled
		}
		k := key[0]
		if sequence {
			sequence = k < '@' || k > '~'
			continue
		}
		if escape {
			escape = false
			if k == '[' || k == 'O' {
				sequence = true
				continue
			}
		}
		switch {
		case k == '\r' || k == '\n':
			if len(value) > 0 {
				d.show(settledDots)
			}
			return string(value), nil
		case k == keyCtrlC, k == keyCtrlD && len(value) == 0:
			d.show(0)
			return "", ErrCancelled
		case k == keyEscape:
			escape = true
		case k == keyBackspace || k == keyDelete:
			_, size := utf8.DecodeLastRune(value)
			value = value[:len(value)-size]
		case k == keyCtrlU || k == keyCtrlW:
			value = value[:0]
		case k >= ' ' || k == keyTab:
			value = append(value, k)
		}
		d.show(utf8.RuneCount(value))
	}
}

// dotRoom returns how many dots fit on the line behind a label. ok is false when out is not a terminal, so
// that dots never end up in a file.
func dotRoom(out io.Writer, label string) (room int, ok bool) {
	f, isFile := out.(*os.File)
	if !isFile || !term.IsTerminal(int(f.Fd())) { //nolint:gosec // a file descriptor fits in an int
		return 0, false
	}
	width, _, err := term.GetSize(int(f.Fd())) //nolint:gosec // a file descriptor fits in an int
	if err != nil || width <= 0 {
		width = 80
	}
	return max(0, min(maxDots, width-utf8.RuneCountInString(label)%width-1)), true
}
