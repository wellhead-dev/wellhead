package cli_test

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wellhead-dev/wellhead/internal/cli"
	"github.com/wellhead-dev/wellhead/internal/vault"
)

func threeKeys(extra map[string]string) *harness {
	ann := map[string]string{
		"wellhead.dev/origin":                   "provided",
		"wellhead.dev/how":                      "The issuer of each key.",
		"wellhead.dev/fields":                   "master_key api_key smtp_password",
		"wellhead.dev/verify":                   "format",
		"wellhead.dev/verify.format.master_key": "master-[a-z]+",
		"wellhead.dev/verify.format.api_key":    "api-[a-z]+",
		"wellhead.dev/lifetime":                 "30d",
	}
	maps.Copy(ann, extra)
	h := newHarness(externalSecret("app", ann, nil))
	h.vault.paths["kv/apps/app"] = &vault.Secret{Data: map[string]string{"master_key": "master-old", "api_key": "api-old", "smtp_password": "smtp-old"}, Version: 4}
	h.vault.meta = map[string]map[string]string{"kv/apps/app": {
		"seeded-by": "someone", "seeded-at": "2026-01-01T00:00:00Z", "expires": "2026-02-01T00:00:00Z",
		"seeded-fields": "api_key master_key smtp_password", "seeded-version": "4", "owner": "team-a",
	}}
	return h
}

func wantData(t *testing.T, h *harness, want map[string]string) {
	t.Helper()
	if got := h.vault.paths["kv/apps/app"].Data; !maps.Equal(got, want) {
		t.Fatalf("vault holds %v, want %v", got, want)
	}
}

func wantMeta(t *testing.T, h *harness, want map[string]string) {
	t.Helper()
	if got := h.vault.meta["kv/apps/app"]; !maps.Equal(got, want) {
		t.Fatalf("metadata %v, want %v", got, want)
	}
}

func TestSeedFieldReplacesOneFieldAndKeepsTheOthers(t *testing.T) {
	h := threeKeys(nil)
	h.prompt.answers = []string{"api-new"}
	if code := h.run("seed", "--rotate", "--field", "api_key", "apps/app"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if len(h.prompt.secret) != 1 || !strings.HasPrefix(h.prompt.secret[0], "api_key ") {
		t.Fatalf("asked %v", h.prompt.secret)
	}
	wantData(t, h, map[string]string{"master_key": "master-old", "api_key": "api-new", "smtp_password": "smtp-old"})
	wantMeta(t, h, map[string]string{
		"seeded-by": "oidc-alice", "seeded-at": "2026-10-27T12:00:00Z", "expires": "2026-11-26T12:00:00Z",
		"seeded-fields": "api_key master_key smtp_password", "seeded-version": "5", "owner": "team-a",
	})
	if len(h.vault.cas) != 1 || h.vault.cas[0] != 4 || len(h.vault.patches) != 0 {
		t.Fatalf("cas %v, patches %d", h.vault.cas, len(h.vault.patches))
	}
	if len(h.cluster.synced) != 1 {
		t.Fatal("no force-sync")
	}
	if !strings.Contains(h.err.String(), "wrote api_key to kv/apps/app (version 5)") {
		t.Fatalf("got %s", h.err.String())
	}
}

func TestSeedFieldIsRepeatable(t *testing.T) {
	h := threeKeys(nil)
	h.prompt.answers = []string{"api-new", "smtp-new"}
	if code := h.run("seed", "--rotate", "--field", "smtp_password", "--field", "api_key", "--no-sync", "apps/app"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	wantData(t, h, map[string]string{"master_key": "master-old", "api_key": "api-new", "smtp_password": "smtp-new"})
}

func TestSeedFieldChecksTheResultingWhole(t *testing.T) {
	h := threeKeys(nil)
	h.vault.paths["kv/apps/app"].Data["master_key"] = "BROKEN"
	h.prompt.answers = []string{"api-new"}
	if code := h.run("seed", "--rotate", "--field", "api_key", "apps/app"); code != 1 || h.vault.writes != 0 || len(h.cluster.synced) != 0 {
		t.Fatalf("a kept field its check rejects must stop the write: exit %d, writes %d", code, h.vault.writes)
	}
	if !strings.Contains(h.err.String(), "field master_key does not have the expected format") || strings.Contains(h.err.String(), "BROKEN") {
		t.Fatalf("got %s", h.err.String())
	}
}

func TestSeedFieldLeavesAnAbsentFieldAbsent(t *testing.T) {
	h := threeKeys(nil)
	delete(h.vault.paths["kv/apps/app"].Data, "smtp_password")
	h.prompt.answers = []string{"api-new"}
	if code := h.run("seed", "--rotate", "--field", "api_key", "--no-sync", "apps/app"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	wantData(t, h, map[string]string{"master_key": "master-old", "api_key": "api-new"})
}

func TestSeedFieldWithoutReadAccessPatchesOnlyTheNamedField(t *testing.T) {
	for _, c := range []struct {
		name, version string
		want          map[string]string
	}{
		{"current record", "4", map[string]string{
			"seeded-by": "oidc-alice", "seeded-at": "2026-10-27T12:00:00Z", "expires": "2026-11-26T12:00:00Z",
			"seeded-fields": "api_key master_key smtp_password", "seeded-version": "5", "owner": "team-a",
		}},
		{"stale record", "3", map[string]string{
			"seeded-by": "oidc-alice", "seeded-at": "2026-10-27T12:00:00Z", "expires": "2026-11-26T12:00:00Z", "owner": "team-a",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := threeKeys(nil)
			ann := h.cluster.es["apps/app"]["metadata"].(map[string]any)["annotations"].(map[string]any)
			delete(ann, "wellhead.dev/verify.format.master_key")
			h.vault.meta["kv/apps/app"]["seeded-version"] = c.version
			h.prompt.answers = []string{"api-new"}
			if code := h.run("seed", "--rotate", "--write-only", "--field", "api_key", "apps/app"); code != 0 {
				t.Fatalf("exit %d: %s", code, h.err.String())
			}
			if len(h.vault.patches) != 1 || !maps.Equal(h.vault.patches[0], map[string]string{"api_key": "api-new"}) || h.vault.cas[0] != 4 || h.vault.reads != 0 {
				t.Fatalf("patches %v, cas %v, reads %d", h.vault.patches, h.vault.cas, h.vault.reads)
			}
			wantData(t, h, map[string]string{"master_key": "master-old", "api_key": "api-new", "smtp_password": "smtp-old"})
			wantMeta(t, h, c.want)
			if len(h.cluster.synced) != 1 {
				t.Fatal("no force-sync")
			}
		})
	}
}

func TestSeedFieldRefusesANameTheExternalSecretDoesNotRead(t *testing.T) {
	for _, name := range []string{"apikey", "", "api_key=hunter2"} {
		h := threeKeys(nil)
		if code := h.run("seed", "--rotate", "--field", "api_key", "--field", name, "apps/app"); code != 2 {
			t.Fatalf("%q: exit %d", name, code)
		}
		if !strings.Contains(h.err.String(), "apps/app reads: api_key, master_key, smtp_password") {
			t.Fatalf("%q: the valid names must be listed: %s", name, h.err.String())
		}
		if strings.Contains(h.err.String(), "hunter2") {
			t.Fatal("a value given by mistake was echoed")
		}
		if len(h.prompt.secret) != 0 || h.vault.reads != 0 || h.vault.writes != 0 {
			t.Fatalf("%q: asked %v, reads %d, writes %d", name, h.prompt.secret, h.vault.reads, h.vault.writes)
		}
	}
}

func TestSeedFieldNeedsRotate(t *testing.T) {
	h := threeKeys(nil)
	if code := h.run("seed", "--field", "api_key", "apps/app"); code != 2 || !strings.Contains(h.err.String(), "--rotate") || h.vault.writes != 0 {
		t.Fatalf("exit %d, writes %d: %s", code, h.vault.writes, h.err.String())
	}
}

func TestSeedFieldNeverOverwritesPreserve(t *testing.T) {
	h := threeKeys(map[string]string{"wellhead.dev/origin": "preserve"})
	if code := h.run("seed", "--rotate", "--field", "api_key", "apps/app"); code != 1 || h.vault.writes != 0 || !strings.Contains(h.err.String(), "never overwrites") {
		t.Fatalf("exit %d, writes %d: %s", code, h.vault.writes, h.err.String())
	}
}

func TestSeedFieldTakesAFileOnlyForANamedField(t *testing.T) {
	file := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(file, []byte("api-file"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := threeKeys(nil)
	if code := h.run("seed", "--rotate", "--field", "api_key", "--no-sync", "apps/app", "api_key=@"+file); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	wantData(t, h, map[string]string{"master_key": "master-old", "api_key": "api-file", "smtp_password": "smtp-old"})
	h = threeKeys(nil)
	h.prompt.answers = []string{"api-new"}
	if code := h.run("seed", "--rotate", "--field", "api_key", "apps/app", "master_key=@"+file); code != 2 || h.vault.writes != 0 || len(h.prompt.secret) != 0 {
		t.Fatalf("a file for a field --field does not name: exit %d, writes %d, asked %v", code, h.vault.writes, h.prompt.secret)
	}
	if !strings.Contains(h.err.String(), "master_key=@") {
		t.Fatalf("got %s", h.err.String())
	}
}

func TestSeedFieldKeepsWhatIsNotAString(t *testing.T) {
	const kept = `"port":5432,"id":12345678901234567890,"options":{"region":"eu","tls":true}`
	var written struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/kv/data/apps/app":
			_, _ = io.WriteString(w, `{"data":{"data":{"api_key":"api-old","master_key":"master-old",`+kept+`},"metadata":{"version":4}}}`)
		case "POST /v1/kv/data/apps/app":
			if err := json.NewDecoder(r.Body).Decode(&written); err != nil {
				t.Error(err)
			}
			_, _ = io.WriteString(w, `{"data":{"version":5}}`)
		default:
			_, _ = io.WriteString(w, `{"data":{}}`)
		}
	}))
	defer srv.Close()
	h := threeKeys(nil)
	h.prompt.answers = []string{"api-new"}
	code := cli.Run(context.Background(), []string{"seed", "--rotate", "--field", "api_key", "--no-sync", "apps/app"}, cli.Deps{
		Stdout: &h.out, Stderr: &h.err, Prompt: h.prompt, Now: func() time.Time { return now },
		Cluster: func(cli.ClusterOptions) (cli.Cluster, error) { return h.cluster, nil },
		Vault:   func() (cli.Vault, error) { return &vault.Client{Addr: srv.URL, HTTP: srv.Client()}, nil },
	})
	if code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	got, err := json.Marshal(written.Data)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"api_key":"api-new","id":12345678901234567890,"master_key":"master-old","options":{"region":"eu","tls":true},"port":5432}`
	if string(got) != want {
		t.Fatalf("wrote %s, want %s", got, want)
	}
}
