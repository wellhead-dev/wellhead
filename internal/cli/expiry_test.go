package cli_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/wellhead-dev/wellhead/internal/cli"
	"github.com/wellhead-dev/wellhead/internal/vault"
	"github.com/wellhead-dev/wellhead/internal/verify"
)

func seeded(extra map[string]string) *harness {
	h := newHarness(registry(nil))
	h.vault.paths["kv/apps/registry"] = &vault.Secret{Data: map[string]string{"username": "robot", "password": "correct-horse"}, Version: 2}
	h.vault.meta = map[string]map[string]string{"kv/apps/registry": extra}
	return h
}

func TestMissingWarnsAboutAStoredExpiry(t *testing.T) {
	for _, c := range []struct {
		name, expires, version string
		want, summary          string
	}{
		{"near", "2026-11-05T12:00:00Z", "2", "expires 2026-11-05; wellhead seed --rotate apps/registry", "0 ok, 2 expiring\n"},
		{"a bare date without a record", "2026-11-05", "", "expires 2026-11-05", "0 ok, 2 expiring\n"},
		{"past", "2026-10-01T00:00:00Z", "2", "expired 2026-10-01", "0 ok, 2 expired\n"},
		{"fourteen days away", "2026-11-10T12:00:00Z", "2", "", "2 ok\n"},
		{"of an older version", "2026-11-05T12:00:00Z", "1", "", "2 ok\n"},
		{"not a date", "soon", "2", "", "1 paths have an expires"},
	} {
		for _, mode := range []string{"read", "--write-only"} {
			meta := map[string]string{"expires": c.expires, "seeded-fields": "password username"}
			if c.version != "" {
				meta["seeded-version"] = c.version
			}
			if mode == "--write-only" && c.version != "2" {
				continue
			}
			h := seeded(meta)
			args := []string{"missing"}
			if mode != "read" {
				args = append(args, mode)
			}
			if code := h.run(args...); code != 0 {
				t.Errorf("%s, %s: a date must not fail missing: exit %d", c.name, mode, code)
			}
			if !strings.Contains(h.err.String(), c.summary) || !strings.Contains(h.out.String(), c.want) {
				t.Errorf("%s, %s: got\n%s%s", c.name, mode, h.out.String(), h.err.String())
			}
			if c.want == "" && strings.Contains(h.out.String(), "apps/registry") {
				t.Errorf("%s, %s: wants no row:\n%s", c.name, mode, h.out.String())
			}
		}
	}
}

func TestSeedDropsTheExpiryOfAValueItReplaces(t *testing.T) {
	h := seeded(map[string]string{"expires": "2026-11-05T12:00:00Z", "seeded-version": "2", "owner": "team-a"})
	delete(h.cluster.es["apps/registry"]["metadata"].(map[string]any)["annotations"].(map[string]any), "wellhead.dev/lifetime")
	h.prompt.answers = []string{"robot2", "correct-horse-battery"}
	if code := h.run("seed", "--rotate", "--no-sync", "apps/registry"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if meta := h.vault.meta["kv/apps/registry"]; meta["expires"] != "" || meta["owner"] != "team-a" {
		t.Fatalf("the old value's expiry must go and other keys stay: %v", meta)
	}
}

func TestMissingVerifyPrefersTheReportedExpiry(t *testing.T) {
	h := seeded(map[string]string{"expires": "2026-11-05T12:00:00Z", "seeded-version": "2"})
	for _, c := range []struct {
		days int
		want string
	}{{100, "2 ok\n"}, {3, "0 ok, 2 expiring\n"}} {
		h.err.Reset()
		reported := func(context.Context, verify.Request) verify.Result {
			return verify.Result{Outcome: verify.Accepted, Expires: now.AddDate(0, 0, c.days)}
		}
		code := cli.Run(context.Background(), []string{"missing", "--verify"}, cli.Deps{
			Stdout: &h.out, Stderr: &h.err, Now: func() time.Time { return now },
			Verifiers: verify.Registry{"format": reported},
			Cluster:   func(cli.ClusterOptions) (cli.Cluster, error) { return h.cluster, nil },
			Vault:     func() (cli.Vault, error) { return h.vault, nil },
		})
		if code != 0 || !strings.Contains(h.err.String(), c.want) {
			t.Errorf("%d days: exit %d, %s", c.days, code, h.err.String())
		}
	}
}
