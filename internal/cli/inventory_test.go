package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInventoryMarkdownMatchesTheGoldenFile(t *testing.T) {
	h := newHarness()
	if code := h.run("inventory", "-o", "markdown", "../../testdata/inventory/manifests"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	got := strings.ReplaceAll(h.out.String(), "../../testdata/", "testdata/")
	golden := "../../testdata/inventory/inventory.md"
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("inventory differs from %s (go test ./internal/cli -run Inventory -update rewrites it):\n%s", golden, got)
	}
}

func inventoryOf(t *testing.T, format, manifests string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.yaml"), []byte(manifests), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness()
	if code := h.run("inventory", "-o", format, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	return strings.ReplaceAll(h.out.String(), dir+string(filepath.Separator), ""), h.err.String()
}

const sharedPath = `
apiVersion: external-secrets.io/v1
kind: ClusterSecretStore
metadata: { name: vault }
spec: { provider: { vault: { server: https://vault.example.com, path: kv } } }
---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: copy
  namespace: one
  annotations: { wellhead.dev/origin: projected }
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: vault }
  data: [{ secretKey: a, remoteRef: { key: shared/api, property: token } }]
---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: owner
  namespace: two
  annotations:
    wellhead.dev/origin: provided
    wellhead.dev/how: "Console, <your team>, then ` + "`<id>`" + `."
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: vault }
  data: [{ secretKey: a, remoteRef: { key: kv/data/shared/api, property: token } }]
---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: twin
  namespace: three
  annotations:
    wellhead.dev/origin: provided
    wellhead.dev/how: "Console, <your team>, then ` + "`<id>`" + `."
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: vault }
  data: [{ secretKey: a, remoteRef: { key: shared/api, property: token } }]
`

func TestInventoryMarkdownListsASharedPathOnce(t *testing.T) {
	out, _ := inventoryOf(t, "markdown", sharedPath)
	want := "## Entered by a person\n\n### `kv/shared/api`\n\n" +
		"- Fields: `token`\n" +
		"- Where to get it: Console, &lt;your team>, then `<id>`.\n" +
		"- Renew: `wellhead seed --rotate two/owner`\n" +
		"- Store: `ClusterSecretStore/vault`\n" +
		"- ExternalSecret: `two/owner` in `x.yaml`\n" +
		"- ExternalSecret: `three/twin` in `x.yaml`\n" +
		"- Also read by: `one/copy` in `x.yaml`\n"
	if !strings.HasSuffix(out, want) {
		t.Fatalf("got:\n%s", out)
	}
}

func TestInventoryMarkdownOffersSeedOnlyWhereItWorks(t *testing.T) {
	es := func(spec string) string {
		return "apiVersion: external-secrets.io/v1\nkind: ExternalSecret\nmetadata:\n  name: app\n  annotations: { wellhead.dev/origin: provided }\nspec:\n  secretStoreRef: { kind: ClusterSecretStore, name: s }\n  data: [{ secretKey: a, remoteRef: " + spec + " }]\n"
	}
	store := func(provider string) string {
		return "---\napiVersion: external-secrets.io/v1\nkind: ClusterSecretStore\nmetadata: { name: s }\nspec: { provider: " + provider + " }\n"
	}
	field, whole := "{ key: k, property: f }", "{ key: k }"
	for name, c := range map[string]struct{ manifests, want string }{
		"store elsewhere": {es(field), "- Renew: `wellhead seed --rotate NAMESPACE/app`\n"},
		"other provider":  {es(field) + store("{ aws: { service: SecretsManager } }"), "- Renew: by hand; `wellhead seed` writes to Vault"},
		"kv version 1":    {es(field) + store("{ vault: { path: kv, version: v1 } }"), "- Renew: by hand; `wellhead seed` writes to Vault"},
		"no field names":  {es(whole) + store("{ vault: { path: kv } }"), "- Renew: by hand; `wellhead seed` needs the field names"},
		"no how":          {es(field), "- Where to get it: not given; add `wellhead.dev/how`\n"},
	} {
		if out, _ := inventoryOf(t, "markdown", c.manifests); !strings.Contains(out, c.want) {
			t.Errorf("%s: got:\n%s", name, out)
		}
	}
}

func TestInventoryMarkdownSeedsAnUnappliedFileFromDisk(t *testing.T) {
	es := `
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: release-bot
  namespace: vault-only
  annotations:
    config.kubernetes.io/local-config: "true"
    wellhead.dev/origin: provided
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: vault }
  data: [{ secretKey: a, remoteRef: { key: ci/release-bot, property: private_key } }]
`
	store := "---\napiVersion: external-secrets.io/v1\nkind: ClusterSecretStore\nmetadata: { name: vault }\nspec: { provider: { vault: { path: kv } } }\n"
	for manifests, mount := range map[string]string{es: "MOUNT", es + store: "kv"} {
		out, _ := inventoryOf(t, "markdown", manifests)
		if !strings.Contains(out, "- Renew: `wellhead seed --rotate -f x.yaml --mount vault="+mount+" vault-only/release-bot`\n") ||
			!strings.Contains(out, "`vault-only/release-bot` in `x.yaml`, not applied to a cluster\n") {
			t.Errorf("got:\n%s", out)
		}
	}
}

func TestInventoryLeavesOutAnUnreadableDate(t *testing.T) {
	out, errOut := inventoryOf(t, "json", `
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: app
  annotations: { wellhead.dev/expires: soon, wellhead.dev/lifetime: 90d }
spec: { secretStoreRef: { name: s } }
`)
	if !strings.Contains(out, `"expires": null`) || !strings.Contains(out, `"lifetime": "90d"`) {
		t.Fatalf("got:\n%s", out)
	}
	if !strings.Contains(errOut, "app: left out: wellhead.dev/expires") {
		t.Fatalf("got %s", errOut)
	}
}
