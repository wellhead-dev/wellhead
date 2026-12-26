package cli

import (
	"fmt"
	"io"
	"net/url"
	"strings"
	"unicode"
)

// Setup is what the start screen says about this machine. It never holds a token.
type Setup struct {
	VaultAddr  string
	VaultLogin string
	LoggedIn   bool
	Cluster    string
	Chart      bool
}

type command struct {
	name, summary string
	examples      []string
}

var commands = []command{
	{"missing", "Find the values your vault does not have yet", []string{
		"helm template my-chart | wellhead missing --mount vault=secret -",
		"wellhead missing --namespace shop",
		"wellhead missing --fail-on expiring --expiring-within 30d",
	}},
	{"seed", "Enter a value, test it and write it to the vault", []string{
		"wellhead seed shop/registry",
		"wellhead seed --missing --namespace shop",
		"wellhead seed --rotate --field password shop/registry",
	}},
	{"inventory", "List every value, what it is for and how to renew it", []string{
		"wellhead inventory kubernetes/",
		"wellhead inventory -o markdown kubernetes/ > docs/keys.md",
	}},
	{"lint", "Check that every ExternalSecret says where its value comes from", []string{
		"wellhead lint kubernetes/",
		"wellhead lint --require-purpose kubernetes/",
	}},
}

type style bool

func (s style) bold(v string) string { return s.wrap("1", v) }

func (s style) dim(v string) string { return s.wrap("2", v) }

func (s style) wrap(code, v string) string {
	if !s {
		return v
	}
	return "\x1b[" + code + "m" + v + "\x1b[0m"
}

func start(w io.Writer, d Deps) {
	s := style(d.Color)
	line := func(format string, a ...any) { _, _ = fmt.Fprintf(w, format+"\n", a...) }
	line("%s %s", s.bold("wellhead"), s.dim(d.Version))
	line("Find the secrets your charts need and your vault does not have.\n")
	line("%s", s.bold("Commands"))
	for _, c := range commands {
		line("  %s  %s", s.bold(fmt.Sprintf("%-9s", c.name)), c.summary)
	}
	line("")
	if d.Setup != nil {
		setup := d.Setup()
		vault, cluster := "not set", "not set"
		if setup.VaultAddr != "" {
			vault = withoutCredentials(setup.VaultAddr)
			if !setup.LoggedIn {
				vault += ", not logged in"
			}
		}
		if setup.Cluster != "" {
			cluster = printable(setup.Cluster)
		}
		line("%s", s.bold("Your setup"))
		line("  vault      %s", vault)
		line("  cluster    %s\n", cluster)
		why, steps := next(setup)
		line("%s %s", s.bold("Next:"), why)
		for _, step := range steps {
			line("  %s", step)
		}
		line("")
	}
	line("%s", s.dim("Examples and flags: wellhead help COMMAND"))
}

func next(s Setup) (string, []string) {
	login := s.VaultLogin
	if login == "" {
		login = "vault login"
	}
	switch {
	case s.VaultAddr == "":
		return "tell wellhead where your vault is, and log in", []string{"export VAULT_ADDR=https://vault.example.com", login}
	case !s.LoggedIn:
		return "log in to the vault", []string{login}
	case s.Chart:
		return "see which values this chart is missing", []string{"helm template . | wellhead missing -"}
	case s.Cluster != "":
		return "see which values the cluster is missing", []string{"wellhead missing"}
	}
	return "see which values a chart is missing", []string{"helm template my-chart | wellhead missing -"}
}

func withoutCredentials(addr string) string {
	u, err := url.Parse(addr)
	if err != nil || u.Host == "" {
		return "set, but not a URL"
	}
	return u.Scheme + "://" + u.Host
}

func printable(v string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, v)
}

func closest(name string) string {
	best, distance := "", 3
	for _, c := range append([]command{{name: "version"}, {name: "help"}}, commands...) {
		if n := edits(name, c.name); n < distance && n < len(c.name)/2+1 {
			best, distance = c.name, n
		}
	}
	return best
}

func edits(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diagonal := row[0]
		row[0] = i + 1
		for j := range len(b) {
			change := diagonal
			if a[i] != b[j] {
				change++
			}
			diagonal = row[j+1]
			row[j+1] = min(change, row[j]+1, diagonal+1)
		}
	}
	return row[len(b)]
}
