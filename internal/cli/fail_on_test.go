package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/wellhead-dev/wellhead/internal/vault"
)

func TestFailOnAnExpiry(t *testing.T) {
	for _, c := range []struct {
		expires string
		args    []string
		want    int
	}{
		{"2026-11-05T12:00:00Z", nil, 0},
		{"2026-11-05T12:00:00Z", []string{"--fail-on", "expiring"}, 1},
		{"2026-11-05T12:00:00Z", []string{"--fail-on", "expired"}, 0},
		{"2026-11-05T12:00:00Z", []string{"--fail-on", "expiring", "--expiring-within", "36h"}, 0},
		{"2026-11-25T12:00:00Z", []string{"--fail-on", "expiring"}, 0},
		{"2026-11-25T12:00:00Z", []string{"--fail-on", "expiring", "--expiring-within", "30d"}, 1},
		{"2026-10-01T00:00:00Z", nil, 0},
		{"2026-10-01T00:00:00Z", []string{"--fail-on", "expired"}, 1},
		{"2026-10-01T00:00:00Z", []string{"--fail-on", "expiring"}, 1},
		{"2026-10-01T00:00:00Z", []string{"--fail-on", "expiring", "-o", "json"}, 1},
	} {
		h := seeded(map[string]string{"expires": c.expires, "seeded-version": "2", "seeded-fields": "password username"})
		if code := h.run(append([]string{"missing"}, c.args...)...); code != c.want {
			t.Errorf("%s with %v: exit %d, want %d: %s", c.expires, c.args, code, c.want, h.err.String())
		}
	}
}

func TestFailOnUnknown(t *testing.T) {
	for _, c := range []struct {
		args []string
		want int
	}{{nil, 0}, {[]string{"--fail-on", "expiring"}, 0}, {[]string{"--fail-on", "unknown"}, 1}} {
		h := seeded(nil)
		if code := h.run(append([]string{"missing", "--write-only"}, c.args...)...); code != c.want {
			t.Errorf("%v: exit %d, want %d: %s", c.args, code, c.want, h.err.String())
		}
	}
}

func TestFailOnRefusesWhatItDoesNotKnow(t *testing.T) {
	for _, args := range [][]string{{"--fail-on", "ok"}, {"--expiring-within", "soon"}, {"--expiring-within", "0d"}, {"-o", "yaml"}} {
		h := seeded(nil)
		if code := h.run(append([]string{"missing"}, args...)...); code != 2 || h.err.Len() == 0 {
			t.Errorf("%v: exit %d, %q", args, code, h.err.String())
		}
	}
}

func TestMissingJSON(t *testing.T) {
	db := externalSecret("db", nil, nil)
	cloud := externalSecret("cloud", nil, map[string]any{"secretStoreRef": map[string]any{"kind": "SecretStore", "name": "aws"}})
	h := newHarness(registry(nil), db, cloud)
	h.vault.paths["kv/apps/registry"] = &vault.Secret{Data: map[string]string{"username": "robot", "password": "correct-horse"}, Version: 2}
	h.vault.meta = map[string]map[string]string{"kv/apps/registry": {"expires": "2026-11-05", "seeded-version": "2"}}
	if code := h.run("missing", "-o", "json"); code != 1 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	var got any
	if err := json.Unmarshal(h.out.Bytes(), &got); err != nil {
		t.Fatalf("not one JSON document: %v\n%s", err, h.out.String())
	}
	want := `{
  "specVersion": "v1alpha1",
  "counts": {
    "expired": 0,
    "expiring": 2,
    "missing": 1,
    "ok": 0,
    "rejected": 0,
    "unknown": 0
  },
  "items": [
    {
      "namespace": "apps",
      "name": "db",
      "origin": null,
      "path": "kv/apps/db",
      "field": "*",
      "state": "missing",
      "detail": "no wellhead.dev/origin annotation",
      "expires": null
    },
    {
      "namespace": "apps",
      "name": "registry",
      "origin": "provided",
      "path": "kv/apps/registry",
      "field": "username",
      "state": "expiring",
      "detail": "expires 2026-11-05; wellhead seed --rotate apps/registry",
      "expires": "2026-11-05T00:00:00Z"
    },
    {
      "namespace": "apps",
      "name": "registry",
      "origin": "provided",
      "path": "kv/apps/registry",
      "field": "password",
      "state": "expiring",
      "detail": "expires 2026-11-05; wellhead seed --rotate apps/registry",
      "expires": "2026-11-05T00:00:00Z"
    }
  ],
  "notChecked": [
    {
      "reason": "SecretStore aws is not a Vault or OpenBao store",
      "externalSecrets": 1
    }
  ]
}
`
	if h.out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", h.out.String(), want)
	}
	if !strings.Contains(h.err.String(), "3 fields: 1 missing") {
		t.Errorf("the summary belongs on standard error: %s", h.err.String())
	}
}

func TestMissingJSONHasNoValue(t *testing.T) {
	h := newHarness(registry(nil))
	h.vault.paths["kv/apps/registry"] = &vault.Secret{Data: map[string]string{"username": "robot", "password": "WRONG PASTE"}, Version: 1}
	if code := h.run("missing", "--verify", "--all", "-o", "json"); code != 1 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if out := h.out.String(); !strings.Contains(out, `"rejected"`) || strings.Contains(out, "WRONG PASTE") || strings.Contains(out, "robot") {
		t.Errorf("got:\n%s", out)
	}
}

func TestMissingJSONWithoutFindingsHasEmptyLists(t *testing.T) {
	h := seeded(nil)
	if code := h.run("missing", "-o", "json"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if out := h.out.String(); !strings.Contains(out, `"items": []`) || !strings.Contains(out, `"notChecked": []`) || !strings.Contains(out, `"ok": 2`) {
		t.Errorf("got:\n%s", out)
	}
	h.out.Reset()
	h.run("missing", "--all", "-o", "json")
	if n := strings.Count(h.out.String(), `"state": "ok"`); n != 2 {
		t.Errorf("--all lists %d ok fields, want 2:\n%s", n, h.out.String())
	}
}
