// Package cli implements the wellhead commands.
package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/wellhead-dev/wellhead/internal/kube"
	"github.com/wellhead-dev/wellhead/internal/manifest"
	"github.com/wellhead-dev/wellhead/internal/prompt"
	"github.com/wellhead-dev/wellhead/internal/redact"
	"github.com/wellhead-dev/wellhead/internal/vault"
	"github.com/wellhead-dev/wellhead/internal/verify"
)

// Cluster is the part of the Kubernetes API wellhead uses.
type Cluster interface {
	ListExternalSecrets(ctx context.Context, ns string) ([]map[string]any, error)
	GetExternalSecret(ctx context.Context, ns, name string) (map[string]any, error)
	GetStore(ctx context.Context, kind, ns, name string) (map[string]any, error)
	ForceSync(ctx context.Context, ns, name string, now time.Time) error
	WaitReady(ctx context.Context, ns, name string, since time.Time, every time.Duration) (kube.Condition, error)
	GetWorkload(ctx context.Context, kind manifest.WorkloadKind, ns, name string) (map[string]any, error)
	Namespace() string
}

// Vault is the part of the KV v2 API wellhead uses.
type Vault interface {
	Read(ctx context.Context, mount, path string) (*vault.Secret, error)
	Write(ctx context.Context, mount, path string, data map[string]any, version int) (int, error)
	Patch(ctx context.Context, mount, path string, data map[string]string, version int) (int, error)
	Metadata(ctx context.Context, mount, path string) (*vault.Metadata, error)
	MergeMetadata(ctx context.Context, mount, path string, custom map[string]string) error
	Self(ctx context.Context) (string, error)
}

// ClusterOptions select a kubeconfig and context.
type ClusterOptions struct {
	Kubeconfig string
	Context    string
}

// Deps is everything the commands need from outside; cmd/wellhead wires it from the environment.
type Deps struct {
	Version     string
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
	Prompt      prompt.Prompter
	Interactive bool
	Now         func() time.Time
	Verifiers   verify.Registry
	Cluster     func(ClusterOptions) (Cluster, error)
	Vault       func() (Vault, error)
	SeededBy    string
	PollEvery   time.Duration
}

const usage = `wellhead makes every ExternalSecret declare where its value comes from.

Usage:
  wellhead lint [--require-purpose] [--store NAME]... [--exclude GLOB]... [PATH]...
  wellhead inventory [--origin ORIGIN]... [--store NAME]... [--exclude GLOB]...
                     [-o table|json|markdown] [PATH]...
  wellhead missing [--namespace NS] [--verify] [--all] [--write-only] [-o table|json]
                   [--fail-on unknown|expiring|expired]... [--expiring-within 14d]
                   [--for KIND/NAME] [-l SELECTOR] [--store NAME]...
                   [--mount STORE=MOUNT]... [--exclude GLOB]... [PATH|-]...
  wellhead seed [--rotate [--field NAME]...] [--write-only] [--no-sync] [--timeout 2m]
                [-f PATH [--mount STORE=MOUNT]... [--exclude GLOB]...] NAMESPACE/NAME [FIELD=@FILE]...
  wellhead seed --missing [--namespace NS] [--write-only] [--no-sync] [--timeout 2m]
                [-f PATH [--mount STORE=MOUNT]... [--exclude GLOB]...]
  wellhead version

lint and inventory read manifests on disk only. missing reads the manifests at PATH, or standard input for
-, and without either the cluster. seed reads the manifests at -f PATH, and without it the cluster. The
cluster comes from KUBECONFIG, the vault from VAULT_ADDR and VAULT_TOKEN (or BAO_ADDR and BAO_TOKEN); a
token that may write a path but not read it works too. Exit status: 0 clean, 1 findings or values not
seeded, 2 usage or connection errors, or an ExternalSecret wellhead could not check.
`

// Run runs one command and returns its exit status.
func Run(ctx context.Context, args []string, d Deps) int {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Verifiers == nil {
		d.Verifiers = verify.Default()
	}
	if d.PollEvery == 0 {
		d.PollEvery = 2 * time.Second
	}
	if len(args) == 0 {
		_, _ = fmt.Fprint(d.Stderr, usage)
		return 2
	}
	secrets := &redact.Set{}
	var err error
	code := 0
	switch args[0] {
	case "lint":
		code, err = lint(args[1:], d)
	case "inventory":
		code, err = inventory(args[1:], d)
	case "missing":
		code, err = missing(ctx, args[1:], d, secrets)
	case "seed":
		code, err = seed(ctx, args[1:], d, secrets)
	case "version", "--version":
		_, _ = fmt.Fprintln(d.Stdout, d.Version)
	case "help", "-h", "--help":
		_, _ = fmt.Fprint(d.Stdout, usage)
	default:
		_, _ = fmt.Fprintf(d.Stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintln(d.Stderr, "wellhead: "+secrets.Error(err).Error())
		if code == 0 {
			code = 2
		}
	}
	return code
}

type multi []string

func (m *multi) String() string { return strings.Join(*m, ",") }

func (m *multi) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func flags(name string, d Deps) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	return fs
}
