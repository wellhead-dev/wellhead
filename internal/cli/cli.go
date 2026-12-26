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
	Color       bool
	CI          bool
	Setup       func() Setup
	Now         func() time.Time
	Verifiers   verify.Registry
	Cluster     func(ClusterOptions) (Cluster, error)
	Vault       func() (Vault, error)
	SeededBy    string
	PollEvery   time.Duration
}

const usage = `wellhead makes every ExternalSecret declare where its value comes from.

Example:
  helm template my-chart | wellhead missing --mount vault=secret -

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
  wellhead help [COMMAND]
  wellhead version

wellhead help COMMAND shows the examples and flags of one command.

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
		if d.Interactive && !d.CI {
			start(d.Stdout, d)
			return 0
		}
		_, _ = fmt.Fprint(d.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "version", "--version":
		_, _ = fmt.Fprintln(d.Stdout, d.Version)
		return 0
	case "help", "-h", "--help":
		return help(ctx, args[1:], d)
	}
	secrets := &redact.Set{}
	code, err := run(ctx, args[0], args[1:], d, secrets)
	if err != nil {
		_, _ = fmt.Fprintln(d.Stderr, "wellhead: "+secrets.Error(err).Error())
		if code == 0 {
			code = 2
		}
	}
	return code
}

func run(ctx context.Context, name string, args []string, d Deps, secrets *redact.Set) (int, error) {
	switch name {
	case "lint":
		return lint(args, d)
	case "inventory":
		return inventory(args, d)
	case "missing":
		return missing(ctx, args, d, secrets)
	case "seed":
		return seed(ctx, args, d, secrets)
	}
	return unknown(name, d), nil
}

type multi []string

func (m *multi) String() string { return strings.Join(*m, ",") }

func (m *multi) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}
