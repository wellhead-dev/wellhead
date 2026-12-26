package cli_test

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/wellhead-dev/wellhead/internal/cli"
	"github.com/wellhead-dev/wellhead/internal/vault"
)

const siteChart = `apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: { name: database, namespace: shop }
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: vault }
  data:
    - { secretKey: username, remoteRef: { key: shop/database, property: username } }
    - { secretKey: password, remoteRef: { key: shop/database, property: password } }
---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: { name: registry, namespace: shop }
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: vault }
  dataFrom:
    - extract: { key: shop/registry }
`

func TestSiteShowsWhatMissingPrints(t *testing.T) {
	page, err := os.ReadFile("../../site/index.html")
	if err != nil {
		t.Fatal(err)
	}
	block := func(pattern string) string {
		m := regexp.MustCompile(pattern).FindSubmatch(page)
		if m == nil {
			t.Fatalf("site/index.html has nothing that matches %s", pattern)
		}
		return string(m[1])
	}
	runs := map[string]string{}
	if err := json.Unmarshal([]byte(block(`(?s)<script type="application/json" id="runs">(.*?)</script>`)), &runs); err != nil {
		t.Fatal(err)
	}
	if first := html.UnescapeString(block(`(?s)<pre id="output"[^>]*><code>(.*?)</code>`)); first != runs["100"] {
		t.Errorf("the page opens with other output than run 100:\n%s", first)
	}
	if demo := html.UnescapeString(block(`(?s)<div class="scene" id="scene-ask">.*?(EXTERNALSECRET .*?)</code>`)); demo != runs["100"] {
		t.Errorf("the demonstration shows other output than run 100:\n%s", demo)
	}
	for _, state := range []string{"000", "001", "010", "011", "100", "101", "110", "111"} {
		h := newHarness()
		database := map[string]string{}
		if state[0] == '1' {
			database["username"] = "x"
		}
		if state[1] == '1' {
			database["password"] = "x"
		}
		if len(database) > 0 {
			h.vault.paths["secret/shop/database"] = &vault.Secret{Data: database, Version: 1}
		}
		if state[2] == '1' {
			h.vault.paths["secret/shop/registry"] = &vault.Secret{Data: map[string]string{"username": "x"}, Version: 1}
		}
		code := cli.Run(context.Background(), []string{"missing", "--mount", "vault=secret", "-"}, cli.Deps{
			Stdin: strings.NewReader(siteChart), Stdout: &h.out, Stderr: &h.err,
			Cluster: func(cli.ClusterOptions) (cli.Cluster, error) { return nil, errors.New("no cluster here") },
			Vault:   func() (cli.Vault, error) { return h.vault, nil },
		})
		if want := map[bool]int{true: 0, false: 1}[state == "111"]; code != want {
			t.Errorf("run %s: exit %d, the page implies %d", state, code, want)
		}
		if got := strings.TrimSpace(h.out.String()); got != runs[state] {
			t.Errorf("run %s: site/index.html shows\n%s\nmissing prints\n%s", state, runs[state], got)
		}
	}
}
