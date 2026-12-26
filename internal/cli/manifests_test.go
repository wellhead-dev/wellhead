package cli_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wellhead-dev/wellhead/internal/cli"
	"github.com/wellhead-dev/wellhead/internal/vault"
)

const rendered = `apiVersion: v1
kind: ConfigMap
metadata: { name: settings }
---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: { name: api }
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: shared }
  data:
    - { secretKey: a, remoteRef: { key: team/api, property: token } }
    - { secretKey: b, remoteRef: { key: team/api, property: absent } }
`

const sharedStore = `apiVersion: external-secrets.io/v1
kind: ClusterSecretStore
metadata: { name: shared }
spec: { provider: { vault: { path: kv, version: v2 } } }
`

func offline(h *harness, stdin string, args ...string) int {
	h.vault.paths["kv/team/api"] = &vault.Secret{Data: map[string]string{"token": "s3cr3t-value"}, Version: 2}
	return cli.Run(context.Background(), append([]string{"missing"}, args...), cli.Deps{
		Stdin: strings.NewReader(stdin), Stdout: &h.out, Stderr: &h.err,
		Cluster: func(cli.ClusterOptions) (cli.Cluster, error) { return nil, errors.New("no cluster here") },
		Vault:   func() (cli.Vault, error) { return h.vault, nil },
	})
}

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMissingManifestsFromStdinWithMount(t *testing.T) {
	h := newHarness()
	if code := offline(h, rendered, "--mount", "shared=kv", "-"); code != 1 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	out := h.out.String()
	if !strings.Contains(out, "kv/team/api") || !strings.Contains(out, "absent") || strings.Contains(out, "token") {
		t.Fatalf("want only the absent field:\n%s", out)
	}
	if !strings.Contains(out, "missing  no wellhead.dev/origin annotation\n") {
		t.Fatalf("want the missing annotation named and no more:\n%s", out)
	}
	if !strings.Contains(h.err.String(), "1 ExternalSecrets in the manifests, 0 not checked") {
		t.Fatalf("got %s", h.err.String())
	}
}

func TestMissingManifestsNamespaceFillsInAndFilters(t *testing.T) {
	other := strings.Replace(rendered, "name: api", "name: other, namespace: elsewhere", 1)
	annotated := strings.Replace(rendered, "name: api", "name: api, annotations: { wellhead.dev/origin: provided }", 1)
	h := newHarness()
	if code := offline(h, annotated+"---\n"+other, "--namespace", "apps", "--mount", "shared=kv", "-"); code != 1 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if out := h.out.String(); !strings.Contains(out, "wellhead seed -f FILE --mount shared=kv apps/api") || strings.Contains(out, "elsewhere") {
		t.Fatalf("got:\n%s", out)
	}
	h = newHarness()
	offline(h, annotated, "--mount", "shared=kv", "-")
	if !strings.Contains(h.out.String(), "wellhead seed -f FILE --mount shared=kv NAMESPACE/api") {
		t.Fatalf("got:\n%s", h.out.String())
	}
}

func TestMissingManifestsResolvesStoresAcrossFilesAndStdin(t *testing.T) {
	dir := t.TempDir()
	store := write(t, dir, "store.yaml", sharedStore)
	h := newHarness()
	if code := offline(h, rendered, "-", store); code != 1 || !strings.Contains(h.out.String(), "kv/team/api") {
		t.Fatalf("exit %d: %s%s", code, h.out.String(), h.err.String())
	}
	write(t, dir, "app.yaml", rendered)
	h = newHarness()
	if code := offline(h, "", dir); code != 1 || !strings.Contains(h.out.String(), "kv/team/api") {
		t.Fatalf("exit %d: %s%s", code, h.out.String(), h.err.String())
	}
}

func TestMissingManifestsUnresolvedStoreIsAnError(t *testing.T) {
	h := newHarness()
	if code := offline(h, rendered, "-"); code != 2 {
		t.Fatalf("an unchecked ExternalSecret must exit 2, got %d", code)
	}
	if got := h.err.String(); !strings.Contains(got, "--mount shared=MOUNT") || !strings.Contains(got, "1 not checked") {
		t.Fatalf("got %s", got)
	}
}

func TestMissingManifestsBrokenFileStillReportsTheRest(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "app.yaml", rendered)
	write(t, dir, "broken.yaml", "a: [b")
	h := newHarness()
	if code := offline(h, "", "--mount", "shared=kv", dir); code != 2 || !strings.Contains(h.out.String(), "absent") || !strings.Contains(h.err.String(), "broken.yaml") {
		t.Fatalf("exit %d: %s%s", code, h.out.String(), h.err.String())
	}
	h = newHarness()
	if code := offline(h, "", "--mount", "shared=kv", "--exclude", "broken.yaml", dir); code != 1 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
}

func TestMissingManifestsRefusesEmptyInputAndMixedFlags(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-"}, "standard input is empty"},
		{[]string{"--context", "prod", "-"}, "--context"},
		{[]string{"--mount", "shared=kv"}, "need a PATH"},
		{[]string{"--mount", "kv", "-"}, "is not STORE=MOUNT"},
		{nil, "no cluster here"},
	} {
		h := newHarness()
		if code := offline(h, "\n", c.args...); code != 2 || !strings.Contains(h.err.String(), c.want) {
			t.Errorf("%v: exit %d, %s", c.args, code, h.err.String())
		}
	}
}

func TestMissingManifestsHintIsACommandSeedTakes(t *testing.T) {
	annotated := strings.Replace(rendered, "name: api", "name: api, namespace: apps, annotations: { wellhead.dev/origin: provided, wellhead.dev/how: ask, wellhead.dev/verify: none }", 1)
	dir := t.TempDir()
	app := write(t, dir, "app.yaml", annotated)
	h := newHarness()
	offline(h, "", "--mount", "shared=kv", "--exclude", "*.txt", app)
	want := "wellhead seed -f " + app + " --mount shared=kv --exclude '*.txt' apps/api"
	if !strings.Contains(h.out.String(), want+"\n") {
		t.Fatalf("want %q in:\n%s", want, h.out.String())
	}
	args := strings.Fields(strings.ReplaceAll(strings.TrimPrefix(want, "wellhead "), "'", ""))
	h.prompt.answers = []string{"v4lue"}
	if code := h.run(args...); code != 0 {
		t.Fatalf("the hint exits %d: %s", code, h.err.String())
	}
}
