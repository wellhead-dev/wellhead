// Package playground runs the wellhead commands against a vault, a cluster and a mail provider that exist only
// in memory. The terminal on wellhead.dev is this package, compiled for the browser.
package playground

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/wellhead-dev/wellhead/internal/cli"
	"github.com/wellhead-dev/wellhead/internal/manifest"
	"github.com/wellhead-dev/wellhead/internal/prompt"
	"github.com/wellhead-dev/wellhead/internal/vault"
	"github.com/wellhead-dev/wellhead/internal/verify"
)

// MailKey is the only key the stand-in for the mail provider accepts.
const MailKey = "demo-mail-key"

const (
	namespace = "shop"
	syncError = "could not get secret data from provider"
)

const help = `wellhead is the real program. helm, kubectl and what they talk to are stand-ins in this tab.

  helm template shop ./shop | wellhead missing --mount vault=secret -
  helm template shop ./shop > shop.yaml
  wellhead seed -f shop.yaml --mount vault=secret --missing
  helm install shop ./shop
  kubectl get pods
  kubectl get externalsecret
  wellhead missing --namespace shop
  wellhead seed --missing --namespace shop
  wellhead missing --all --mount vault=secret platform
  wellhead inventory platform
  wellhead help

Also: ls, cat, clear, reset
`

//go:embed shop platform
var files embed.FS

// Session is one visitor's shell, with its own vault and cluster. Its files are in the working directory.
type Session struct {
	version string
	out     io.Writer
	prompt  prompt.Prompter
	vault   *memoryVault
	cluster *memoryCluster
	now     func() time.Time
}

// Value is one field the chart asks for.
type Value struct {
	Secret  string `json:"secret"`
	Field   string `json:"field"`
	Present bool   `json:"present"`
}

// State is what the panes beside the terminal show.
type State struct {
	Installed bool    `json:"installed"`
	Rendered  bool    `json:"rendered"`
	Pod       string  `json:"pod"`
	Values    []Value `json:"values"`
}

// New writes the example chart and the platform manifests to the working directory and starts a session.
func New(version string, out io.Writer, p prompt.Prompter, now func() time.Time) (*Session, error) {
	v := &memoryVault{
		paths: map[string]*vault.Secret{
			"secret/shop/database":     stored("username", "shop"),
			"secret/platform/payments": stored("api_key", "stand-in"),
			"secret/platform/sessions": stored("key", "stand-in"),
			"secret/platform/storage":  stored("token", "stand-in"),
			"secret/platform/registry": stored("password", "stand-in"),
		},
		meta: map[string]map[string]string{
			"secret/platform/payments": {"expires": now().Add(6 * 24 * time.Hour).UTC().Format(time.RFC3339)},
		},
	}
	s := &Session{
		version: version, out: out, prompt: p, vault: v, now: now,
		cluster: &memoryCluster{vault: v, synced: map[string]time.Time{}},
	}
	return s, os.CopyFS(".", files)
}

func stored(field, value string) *vault.Secret {
	return &vault.Secret{Data: map[string]string{field: value}, Version: 1}
}

// State reports what the vault and the cluster hold now.
func (s *Session) State() State {
	_, err := os.Stat("shop.yaml")
	return State{
		Installed: len(s.cluster.installed) > 0,
		Rendered:  err == nil,
		Pod:       s.pod(),
		Values: []Value{
			{"database", "username", s.vault.holds("shop/database", "username")},
			{"database", "password", s.vault.holds("shop/database", "password")},
			{"mail", "api_key", s.vault.holds("shop/mail", "api_key")},
		},
	}
}

func (s *Session) pod() string {
	switch {
	case len(s.cluster.installed) == 0:
		return ""
	case s.cluster.ready(namespace+"/database") && s.cluster.ready(namespace+"/mail"):
		return "Running"
	}
	return "CreateContainerConfigError"
}

// Run runs one line and returns its exit status.
func (s *Session) Run(ctx context.Context, line string) int {
	words, err := quoted(line)
	if err != nil {
		_, _ = fmt.Fprintln(s.out, "sh: "+err.Error())
		return 2
	}
	if len(words) == 0 {
		return 0
	}
	var file string
	if i := slices.Index(words, ">"); i >= 0 {
		if i != len(words)-2 {
			_, _ = fmt.Fprintln(s.out, "sh: a > needs one file name after it")
			return 2
		}
		file, words = words[i+1], words[:i]
	}
	var in io.Reader = strings.NewReader("")
	for {
		i := slices.Index(words, "|")
		command := words
		if i >= 0 {
			command = words[:i]
		}
		if len(command) == 0 {
			_, _ = fmt.Fprintln(s.out, "sh: a command is missing beside |")
			return 2
		}
		var buffer bytes.Buffer
		out := s.out
		if i >= 0 || file != "" {
			out = &buffer
		}
		code := s.command(ctx, command, in, out)
		if i < 0 {
			if file != "" {
				if err := os.WriteFile(filepath.Base(file), buffer.Bytes(), 0o600); err != nil {
					_, _ = fmt.Fprintln(s.out, "sh: "+err.Error())
					return 1
				}
			}
			return code
		}
		in, words = &buffer, words[i+1:]
	}
}

func (s *Session) command(ctx context.Context, words []string, in io.Reader, out io.Writer) int {
	fail := func(format string, a ...any) int {
		_, _ = fmt.Fprintf(s.out, format+"\n", a...)
		return 1
	}
	switch words[0] {
	case "wellhead":
		return s.wellhead(ctx, words[1:], in, out)
	case "helm":
		return s.helm(words[1:], out, fail)
	case "kubectl":
		return s.kubectl(words[1:], out, fail)
	case "help":
		_, _ = fmt.Fprint(out, help)
	case "ls":
		dir := "."
		if len(words) > 1 {
			dir = words[1]
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return fail("ls: %s: no such directory", dir)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() {
				name += "/"
			}
			_, _ = fmt.Fprintln(out, name)
		}
	case "cat":
		if len(words) == 1 {
			_, _ = io.Copy(out, in)
			return 0
		}
		for _, name := range words[1:] {
			data, err := os.ReadFile(name) //nolint:gosec // the session's own files
			if err != nil {
				return fail("cat: %s: no such file", name)
			}
			_, _ = out.Write(data)
		}
	default:
		return fail("%s: not in this terminal. Type help to see what is.", words[0])
	}
	return 0
}

func (s *Session) wellhead(ctx context.Context, args []string, in io.Reader, out io.Writer) int {
	verifiers := verify.Default()
	for kind, check := range verifiers {
		verifiers[kind] = func(ctx context.Context, r verify.Request) verify.Result {
			r.HTTP = &http.Client{Transport: mailProvider{}}
			return check(ctx, r)
		}
	}
	return cli.Run(ctx, args, cli.Deps{
		Version: s.version, Stdin: in, Stdout: out, Stderr: s.out, Prompt: s.prompt, Interactive: true,
		Now: s.now, Verifiers: verifiers, SeededBy: "you", PollEvery: time.Millisecond,
		Cluster: func(cli.ClusterOptions) (cli.Cluster, error) { return s.cluster, nil },
		Vault:   func() (cli.Vault, error) { return s.vault, nil },
		Setup: func() cli.Setup {
			return cli.Setup{VaultAddr: "https://vault.example.com", VaultLogin: "vault login", LoggedIn: true, Cluster: "example"}
		},
	})
}

func render() (string, error) {
	names, err := filepath.Glob("shop/templates/*.yaml")
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, name := range names {
		data, err := os.ReadFile(name) //nolint:gosec // the session's own files
		if err != nil {
			return "", err
		}
		_, _ = fmt.Fprintf(&b, "---\n# Source: %s\n%s", name, strings.ReplaceAll(string(data), "{{ .Release.Namespace }}", namespace))
	}
	return b.String(), nil
}

func (s *Session) helm(args []string, out io.Writer, fail func(string, ...any) int) int {
	if len(args) == 0 || !slices.Contains([]string{"template", "install", "upgrade"}, args[0]) {
		return fail("helm: this stand-in knows template, install and upgrade")
	}
	if !slices.ContainsFunc(args, func(a string) bool { return strings.TrimSuffix(strings.TrimPrefix(a, "./"), "/") == "shop" }) {
		return fail("helm: name the chart, as in: helm %s shop ./shop", args[0])
	}
	text, err := render()
	if err != nil {
		return fail("helm: %s", err)
	}
	if args[0] == "template" {
		_, _ = fmt.Fprint(out, text)
		return 0
	}
	if args[0] == "install" && len(s.cluster.installed) > 0 {
		return fail("Error: INSTALLATION FAILED: cannot reuse a name that is still in use")
	}
	docs, err := manifest.ParseFor("shop.yaml", []byte(text), func(map[string]any) bool { return true })
	if err != nil {
		return fail("helm: %s", err)
	}
	s.cluster.installed = docs
	for _, d := range docs {
		s.cluster.sync(manifest.Ref(d.Object), s.now())
	}
	_, _ = fmt.Fprintf(out, "NAME: shop\nNAMESPACE: %s\nSTATUS: deployed\n", namespace)
	return 0
}

func (s *Session) kubectl(args []string, out io.Writer, fail func(string, ...any) int) int {
	if len(args) < 2 || args[0] != "get" {
		return fail("kubectl: this stand-in knows get pods and get externalsecret")
	}
	table := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	defer func() { _ = table.Flush() }()
	switch strings.TrimSuffix(args[1], "s") {
	case "pod", "po":
		if s.pod() == "" {
			return fail("No resources found in %s namespace.", namespace)
		}
		ready := "0/1"
		if s.pod() == "Running" {
			ready = "1/1"
		}
		_, _ = fmt.Fprintf(table, "NAME\tREADY\tSTATUS\tRESTARTS\nshop-7d9c5b8f6-x4k2p\t%s\t%s\t0\n", ready, s.pod())
	case "externalsecret", "e":
		if len(s.cluster.installed) == 0 {
			return fail("No resources found in %s namespace.", namespace)
		}
		_, _ = fmt.Fprintln(table, "NAME\tSTORETYPE\tSTORE\tREFRESH INTERVAL\tSTATUS\tREADY\tLAST SYNC")
		for _, name := range []string{"database", "mail"} {
			status, ready, last := "SecretSyncedError", "False", ""
			if s.cluster.ready(namespace + "/" + name) {
				status, ready, last = "SecretSynced", "True", "0s"
				if at, ok := s.cluster.synced[namespace+"/"+name]; ok {
					last = s.now().Sub(at).Truncate(time.Second).String()
				}
			}
			_, _ = fmt.Fprintf(table, "%s\tClusterSecretStore\tvault\t1h0m0s\t%s\t%s\t%s\n", name, status, ready, last)
		}
	default:
		return fail("kubectl: this stand-in knows get pods and get externalsecret")
	}
	return 0
}
