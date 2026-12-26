package cli_test

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/wellhead-dev/wellhead/internal/cli"
	"github.com/wellhead-dev/wellhead/internal/prompt"
	"github.com/wellhead-dev/wellhead/internal/vault"
)

func shopSecret(meta, origin string) string {
	return `---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  ` + meta + `
  annotations:
    wellhead.dev/origin: ` + origin + `
    wellhead.dev/how: The issuer of the token.
    wellhead.dev/verify: format
    wellhead.dev/verify.format.token: "tok-[a-z]+"
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: shared }
  data:
    - { secretKey: token, remoteRef: { key: shop/api, property: token } }
`
}

func seedFiles(h *harness, args ...string) int {
	return cli.Run(context.Background(), append([]string{"seed"}, args...), cli.Deps{
		Stdout: &h.out, Stderr: &h.err, Prompt: h.prompt, Now: func() time.Time { return now },
		Cluster: func(cli.ClusterOptions) (cli.Cluster, error) { return nil, errors.New("no cluster here") },
		Vault:   func() (cli.Vault, error) { return h.vault, nil },
	})
}

func TestSeedManifestsNeedsNoCluster(t *testing.T) {
	file := write(t, t.TempDir(), "rendered.yaml", shopSecret("name: api", "provided"))
	h := newHarness()
	h.prompt.answers = []string{"tok-a"}
	if code := seedFiles(h, "-f", file, "--mount", "shared=kv", "shop/api"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if got := h.vault.paths["kv/shop/api"].Data; !maps.Equal(got, map[string]string{"token": "tok-a"}) {
		t.Fatalf("vault holds %v", got)
	}
	if !strings.Contains(h.err.String(), "shop/api (provided)") || !strings.Contains(h.err.String(), "not synced") {
		t.Fatalf("got %s", h.err.String())
	}
}

func TestSeedManifestsRefusesWhatItCannotPlace(t *testing.T) {
	dir := t.TempDir()
	one := write(t, dir, "one.yaml", shopSecret("name: api\n  namespace: shop", "provided"))
	two := write(t, dir, "two.yaml", shopSecret("name: api\n  namespace: shop", "provided"))
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"unknown store", []string{"-f", one, "shop/api"}, "--mount shared=MOUNT"},
		{"twice", []string{"-f", one, "-f", two, "--mount", "shared=kv", "shop/api"}, "2 times"},
		{"absent", []string{"-f", one, "--mount", "shared=kv", "shop/other"}, "not in the manifests"},
		{"standard input", []string{"-f", "-", "shop/api"}, "-f FILE"},
		{"cluster flags", []string{"-f", one, "--context", "prod", "shop/api"}, "--context"},
		{"mount without -f", []string{"--mount", "shared=kv", "shop/api"}, "need -f"},
	} {
		h := newHarness()
		h.prompt.answers = []string{"tok-a"}
		if code := seedFiles(h, c.args...); code != 2 || h.vault.writes != 0 || !strings.Contains(h.err.String(), c.want) {
			t.Errorf("%s: exit %d, writes %d: %s", c.name, code, h.vault.writes, h.err.String())
		}
	}
}

func provided(name string, extra map[string]string) map[string]any {
	ann := map[string]string{
		"wellhead.dev/origin":              "provided",
		"wellhead.dev/how":                 "The issuer of the token.",
		"wellhead.dev/fields":              "token",
		"wellhead.dev/verify":              "format",
		"wellhead.dev/verify.format.token": "tok-[a-z]+",
	}
	maps.Copy(ann, extra)
	return externalSecret(name, ann, nil)
}

func TestSeedMissingAsksOnlyWhatIsAbsentAndGoesOn(t *testing.T) {
	h := newHarness(provided("a", nil), provided("b", nil), provided("c", nil), provided("d", nil), provided("e", nil))
	h.vault.paths["kv/apps/b"] = &vault.Secret{Data: map[string]string{"token": "tok-kept"}, Version: 3}
	h.prompt.answers = []string{"tok-a", "WRONG", "", "tok-e"}
	if code := h.run("seed", "--missing"); code != 1 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if len(h.prompt.secret) != 4 || h.vault.writes != 2 || h.vault.paths["kv/apps/b"].Version != 3 {
		t.Fatalf("asked %v, writes %d", h.prompt.secret, h.vault.writes)
	}
	if strings.Join(h.cluster.synced, " ") != "apps/a apps/e" {
		t.Fatalf("synced %v", h.cluster.synced)
	}
	out := h.err.String()
	if !strings.Contains(out, "5 ExternalSecrets, 2 seeded, 2 not seeded: apps/c, apps/d") || !strings.Contains(out, "apps/e is Ready") || strings.Contains(out, "WRONG") {
		t.Fatalf("got %s", out)
	}
	h.prompt.answers = []string{"tok-c", "tok-d"}
	if code := h.run("seed", "--missing", "--no-sync"); code != 0 || h.vault.writes != 4 || len(h.cluster.synced) != 2 {
		t.Fatalf("a second run asks only what is left: exit %d, writes %d", code, h.vault.writes)
	}
}

func TestSeedMissingSkipsWhatNoPersonEnters(t *testing.T) {
	minted := externalSecret("minted", map[string]string{"wellhead.dev/origin": "minted"}, nil)
	aws := externalSecret("aws", nil, map[string]any{"secretStoreRef": map[string]any{"name": "aws"}})
	h := newHarness(minted, aws)
	if code := h.run("seed", "--missing"); code != 0 || !strings.Contains(h.err.String(), "minted: ") || !strings.Contains(h.err.String(), "not a Vault or OpenBao store") {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	h = newHarness(externalSecret("bare", nil, nil))
	if code := h.run("seed", "--missing"); code != 1 || !strings.Contains(h.err.String(), "do not meet spec") {
		t.Fatalf("an ExternalSecret without annotations must not look done: exit %d: %s", code, h.err.String())
	}
}

type endsAfter struct {
	*fakePrompt
}

func (p endsAfter) Secret(label string) (string, error) {
	if len(p.answers) == 0 {
		return "", prompt.ErrCancelled
	}
	return p.fakePrompt.Secret(label)
}

func TestSeedMissingStopsWhenThePersonDoes(t *testing.T) {
	h := newHarness(provided("a", nil), provided("b", nil), provided("c", nil))
	h.prompt.answers = []string{"tok-a"}
	code := cli.Run(context.Background(), []string{"seed", "--missing"}, cli.Deps{
		Stdout: &h.out, Stderr: &h.err, Prompt: endsAfter{h.prompt}, Now: func() time.Time { return now },
		Cluster: func(cli.ClusterOptions) (cli.Cluster, error) { return h.cluster, nil },
		Vault:   func() (cli.Vault, error) { return h.vault, nil },
	})
	if code != 1 || h.vault.writes != 1 || len(h.cluster.synced) != 1 {
		t.Fatalf("exit %d, writes %d, synced %v", code, h.vault.writes, h.cluster.synced)
	}
	if out := h.err.String(); !strings.Contains(out, "3 ExternalSecrets, 1 seeded") || !strings.Contains(out, "cancelled at apps/b") {
		t.Fatalf("got %s", out)
	}
}

func TestSeedMissingFromManifests(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "api.yaml", shopSecret("name: api\n  namespace: shop", "provided"))
	write(t, dir, "same-path.yaml", shopSecret("name: worker\n  namespace: shop", "preserve"))
	h := newHarness()
	h.prompt.answers = []string{"tok-a"}
	if code := seedFiles(h, "--missing", "-f", dir, "--mount", "shared=kv"); code != 0 || h.vault.writes != 1 {
		t.Fatalf("a path two ExternalSecrets read is asked once: exit %d, writes %d: %s", code, h.vault.writes, h.err.String())
	}
	write(t, dir, "broken.yaml", "a: [b")
	h = newHarness()
	h.prompt.answers = []string{"tok-a"}
	if code := seedFiles(h, "--missing", "-f", dir, "--mount", "shared=kv"); code != 2 || h.vault.writes != 1 || !strings.Contains(h.err.String(), "broken.yaml") {
		t.Fatalf("exit %d, writes %d: %s", code, h.vault.writes, h.err.String())
	}
	h = newHarness()
	if code := seedFiles(h, "--missing", "-f", dir, "--exclude", "broken.yaml"); code != 2 || !strings.Contains(h.err.String(), "--mount shared=MOUNT") {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
}

func TestSeedMissingRefusesMixedArguments(t *testing.T) {
	for _, args := range [][]string{
		{"--missing", "--rotate"},
		{"--missing", "apps/a"},
		{"--missing", "token=@file"},
		{"--missing", "--field", "token"},
		{"--namespace", "apps", "apps/a"},
	} {
		h := newHarness(provided("a", nil))
		if code := h.run(append([]string{"seed"}, args...)...); code != 2 || len(h.prompt.secret) != 0 || h.vault.reads != 0 {
			t.Errorf("%v: exit %d: %s", args, code, h.err.String())
		}
	}
}
