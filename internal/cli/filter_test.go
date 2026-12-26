package cli_test

import (
	"strings"
	"testing"
)

const shop = `apiVersion: external-secrets.io/v1
kind: ClusterSecretStore
metadata: { name: shared }
spec: { provider: { vault: { path: kv, version: v2 } } }
---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: { name: database, labels: { app: shop, tier: data } }
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: shared }
  target: { name: shop-db }
  data: [{ secretKey: a, remoteRef: { key: shop/database, property: password } }]
---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: { name: registry, labels: { app: shop } }
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: shared }
  data: [{ secretKey: a, remoteRef: { key: shop/registry, property: token } }]
---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: { name: mail }
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: other }
  data: [{ secretKey: a, remoteRef: { key: shop/mail, property: key } }]
---
apiVersion: apps/v1
kind: Deployment
metadata: { name: shop }
spec:
  template:
    spec:
      imagePullSecrets: [{ name: registry }]
      containers:
        - name: shop
          envFrom: [{ secretRef: { name: shop-db } }, { secretRef: { name: by-hand } }]
`

func paths(out string) string {
	var found []string
	for _, p := range []string{"database", "registry", "mail"} {
		if strings.Contains(out, "kv/shop/"+p) {
			found = append(found, p)
		}
	}
	return strings.Join(found, ",")
}

func TestMissingSelects(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		args       []string
	}{
		{"nothing", "database,registry,mail", nil},
		{"store", "database,registry", []string{"--store", "shared"}},
		{"two stores", "database,registry,mail", []string{"--store", "shared", "--store", "other"}},
		{"label", "database,registry", []string{"-l", "app=shop"}},
		{"two labels", "database", []string{"-l", "app=shop,tier=data"}},
		{"label unequal", "registry,mail", []string{"-l", "tier!=data"}},
		{"label present", "database", []string{"-l", "tier"}},
		{"label absent", "mail", []string{"-l", "!app"}},
		{"store and label", "mail", []string{"--store", "other", "-l", "!app"}},
		{"workload", "database,registry", []string{"--for", "deploy/shop"}},
		{"workload and label", "database", []string{"--for", "Deployment/shop", "-l", "tier=data"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness()
			args := append([]string{"--mount", "other=kv"}, tc.args...)
			if code := offline(h, shop, append(args, "-")...); code != 1 {
				t.Fatalf("exit %d: %s", code, h.err.String())
			}
			if got := paths(h.out.String()); got != tc.want {
				t.Fatalf("got %s, want %s:\n%s", got, tc.want, h.out.String())
			}
		})
	}
}

func TestMissingForNamesSecretsWithoutAnExternalSecret(t *testing.T) {
	h := newHarness()
	offline(h, shop, "--mount", "other=kv", "--for", "deploy/shop", "-")
	for _, want := range []string{
		"deployment/shop uses 3 Secrets, 2 from the ExternalSecrets checked here\n",
		"not from an ExternalSecret checked here: by-hand\n",
	} {
		if !strings.Contains(h.err.String(), want) {
			t.Fatalf("want %q in %s", want, h.err.String())
		}
	}
}

func TestMissingRefusesASelectionThatCannotMatch(t *testing.T) {
	two := shop + "---\napiVersion: apps/v1\nkind: Deployment\nmetadata: { name: shop, namespace: other }\n"
	for _, tc := range []struct {
		name, in, want string
		args           []string
	}{
		{"store typo", shop, "no ExternalSecret matches", []string{"--store", "shraed"}},
		{"label typo", shop, "no ExternalSecret matches", []string{"-l", "app=shpo"}},
		{"selector syntax", shop, "is not a label selector", []string{"-l", "app in (shop)"}},
		{"negated value", shop, "is not a label selector", []string{"-l", "!app=shop"}},
		{"kind", shop, "is not KIND/NAME", []string{"--for", "service/shop"}},
		{"no kind", shop, "is not KIND/NAME", []string{"--for", "shop"}},
		{"two workloads", shop, "give one workload", []string{"--for", "deploy/shop", "--for", "sts/shop"}},
		{"absent", shop, "Deployment web is not in the manifests", []string{"--for", "deploy/web"}},
		{"ambiguous", two, "more than one Deployment shop", []string{"--for", "deploy/shop"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness()
			if code := offline(h, tc.in, append(tc.args, "-")...); code != 2 {
				t.Fatalf("exit %d: %s", code, h.err.String())
			}
			if !strings.Contains(h.err.String(), tc.want) {
				t.Fatalf("want %q in %s", tc.want, h.err.String())
			}
		})
	}
}

func TestMissingForInTheCluster(t *testing.T) {
	h := newHarness()
	store := map[string]any{"kind": "ClusterSecretStore", "name": "vault"}
	es := func(ns string) map[string]any {
		return map[string]any{
			"metadata": map[string]any{"name": "login", "namespace": ns},
			"spec": map[string]any{
				"secretStoreRef": store,
				"data":           []any{map[string]any{"remoteRef": map[string]any{"key": ns + "/login", "property": "token"}}},
			},
		}
	}
	h.cluster.es = map[string]map[string]any{"apps/login": es("apps"), "other/login": es("other")}
	h.cluster.workloads = map[string]map[string]any{"apps/cronjobs/report": {
		"metadata": map[string]any{"name": "report", "namespace": "apps"},
		"spec": map[string]any{"jobTemplate": map[string]any{"spec": map[string]any{"template": map[string]any{"spec": map[string]any{
			"volumes": []any{map[string]any{"secret": map[string]any{"secretName": "login"}}},
		}}}}},
	}}
	if code := h.run("missing", "--for", "cronjob/report"); code != 1 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if out := h.out.String(); !strings.Contains(out, "kv/apps/login") || strings.Contains(out, "kv/other/login") {
		t.Fatalf("want the namespace of the workload only:\n%s", out)
	}
	h.err.Reset()
	if code := h.run("missing", "--for", "cronjob/absent"); code != 2 || !strings.Contains(h.err.String(), "cronjob/absent") {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
}
