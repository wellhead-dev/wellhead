// Command wellhead finds, seeds, verifies and lints the values External Secrets Operator ExternalSecrets read.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/wellhead-dev/wellhead/internal/cli"
	"github.com/wellhead-dev/wellhead/internal/kube"
	"github.com/wellhead-dev/wellhead/internal/prompt"
	"github.com/wellhead-dev/wellhead/internal/vault"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	terminal := prompt.NewTerminal()
	code := cli.Run(ctx, os.Args[1:], cli.Deps{
		Version:     version,
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Prompt:      terminal,
		Interactive: terminal.Interactive(),
		Color:       color(os.Stdout),
		CI:          os.Getenv("CI") != "",
		Setup:       setup,
		SeededBy:    os.Getenv("WELLHEAD_SEEDED_BY"),
		Cluster: func(o cli.ClusterOptions) (cli.Cluster, error) {
			cfg, err := kube.Load(kube.Options{Kubeconfig: o.Kubeconfig, Context: o.Context})
			if err != nil {
				return nil, err
			}
			return kube.New(cfg), nil
		},
		Vault: vaultFromEnv,
	})
	stop()
	os.Exit(code)
}

func env(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}

func color(out *os.File) bool {
	return os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" && term.IsTerminal(int(out.Fd())) //nolint:gosec // a file descriptor fits in an int
}

func setup() cli.Setup {
	s := cli.Setup{VaultAddr: env("VAULT_ADDR", "BAO_ADDR"), VaultLogin: "vault login", LoggedIn: vaultToken() != ""}
	if os.Getenv("VAULT_ADDR") == "" && s.VaultAddr != "" {
		s.VaultLogin = "bao login"
	}
	if cfg, err := kube.Load(kube.Options{}); err == nil {
		s.Cluster = cfg.Context
	}
	_, err := os.Stat("Chart.yaml")
	s.Chart = err == nil
	return s
}

func vaultToken() string {
	if token := env("VAULT_TOKEN", "BAO_TOKEN"); token != "" {
		return token
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	for _, f := range []string{".vault-token", ".bao-token"} {
		if b, err := os.ReadFile(filepath.Join(home, f)); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return ""
}

func vaultFromEnv() (cli.Vault, error) {
	addr := env("VAULT_ADDR", "BAO_ADDR")
	if addr == "" {
		return nil, errors.New("set VAULT_ADDR or BAO_ADDR")
	}
	token := vaultToken()
	if token == "" {
		return nil, errors.New("set VAULT_TOKEN or BAO_TOKEN, or log in with the vault or bao CLI")
	}
	tlsConf := &tls.Config{MinVersion: tls.VersionTLS12}
	if ca := env("VAULT_CACERT", "BAO_CACERT"); ca != "" {
		pem, err := os.ReadFile(ca) //nolint:gosec // the CA file the person configured
		if err != nil {
			return nil, err
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New(ca + " holds no PEM certificate")
		}
		tlsConf.RootCAs = pool
	}
	return &vault.Client{
		Addr:      addr,
		Token:     token,
		Namespace: env("VAULT_NAMESPACE", "BAO_NAMESPACE"),
		HTTP:      &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{TLSClientConfig: tlsConf, Proxy: http.ProxyFromEnvironment}},
	}, nil
}
