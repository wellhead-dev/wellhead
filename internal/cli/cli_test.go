package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wellhead-dev/wellhead/internal/cli"
	"github.com/wellhead-dev/wellhead/internal/kube"
	"github.com/wellhead-dev/wellhead/internal/manifest"
	"github.com/wellhead-dev/wellhead/internal/vault"
)

var now = time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)

type fakeCluster struct {
	es        map[string]map[string]any
	workloads map[string]map[string]any
	synced    []string
}

func (f *fakeCluster) Namespace() string { return "apps" }

func (f *fakeCluster) GetWorkload(_ context.Context, kind manifest.WorkloadKind, ns, name string) (map[string]any, error) {
	w, ok := f.workloads[ns+"/"+kind.Resource+"/"+name]
	if !ok {
		return nil, kube.ErrNotFound
	}
	return w, nil
}

func (f *fakeCluster) ListExternalSecrets(context.Context, string) ([]map[string]any, error) {
	var out []map[string]any
	for _, e := range f.es {
		out = append(out, e)
	}
	return out, nil
}

func (f *fakeCluster) GetExternalSecret(_ context.Context, ns, name string) (map[string]any, error) {
	e, ok := f.es[ns+"/"+name]
	if !ok {
		return nil, kube.ErrNotFound
	}
	return e, nil
}

func (f *fakeCluster) GetStore(_ context.Context, kind, _, name string) (map[string]any, error) {
	switch {
	case kind == "ClusterSecretStore" && name == "vault":
		return map[string]any{"spec": map[string]any{"provider": map[string]any{"vault": map[string]any{"path": "kv", "version": "v2"}}}}, nil
	case name == "aws":
		return map[string]any{"spec": map[string]any{"provider": map[string]any{"aws": map[string]any{}}}}, nil
	}
	return nil, kube.ErrNotFound
}

func (f *fakeCluster) ForceSync(_ context.Context, ns, name string, _ time.Time) error {
	f.synced = append(f.synced, ns+"/"+name)
	return nil
}

func (f *fakeCluster) WaitReady(context.Context, string, string, time.Time, time.Duration) (kube.Condition, error) {
	return kube.Condition{Status: "True"}, nil
}

type fakeVault struct {
	paths    map[string]*vault.Secret
	meta     map[string]map[string]string
	deleted  map[string]bool
	writes   int
	reads    int
	cas      []int
	patches  []map[string]string
	noRead   bool
	noMeta   bool
	noUpdate bool
}

func denied(method, path string) error {
	return fmt.Errorf("%s %s: %w", method, path, vault.ErrPermissionDenied)
}

func (f *fakeVault) Read(_ context.Context, mount, path string) (*vault.Secret, error) {
	f.reads++
	if f.noRead {
		return nil, denied("GET", mount+"/data/"+path)
	}
	s, ok := f.paths[mount+"/"+path]
	if !ok {
		return nil, vault.ErrNotFound
	}
	if f.deleted[mount+"/"+path] {
		return nil, &vault.NotLiveError{Version: s.Version}
	}
	cp := &vault.Secret{Data: map[string]string{}, Version: s.Version, Custom: f.meta[mount+"/"+path]}
	for k, v := range s.Data {
		cp.Data[k] = v
	}
	return cp, nil
}

func (f *fakeVault) current(key string) int {
	if cur := f.paths[key]; cur != nil {
		return cur.Version
	}
	return 0
}

func (f *fakeVault) Write(_ context.Context, mount, path string, data map[string]any, version int) (int, error) {
	key := mount + "/" + path
	f.cas = append(f.cas, version)
	if f.noUpdate && (f.paths[key] != nil || f.meta[key] != nil) {
		return 0, denied("POST", mount+"/data/"+path)
	}
	if version != f.current(key) {
		return 0, errors.New("check-and-set parameter did not match")
	}
	f.writes++
	delete(f.deleted, key)
	stored := map[string]string{}
	for k, v := range data {
		stored[k] = v.(string)
	}
	f.paths[key] = &vault.Secret{Data: stored, Version: f.current(key) + 1}
	return f.paths[key].Version, nil
}

func (f *fakeVault) Patch(_ context.Context, mount, path string, data map[string]string, version int) (int, error) {
	key := mount + "/" + path
	cur := f.paths[key]
	if cur == nil || f.deleted[key] {
		return 0, vault.ErrNotFound
	}
	f.cas = append(f.cas, version)
	if version != cur.Version {
		return 0, errors.New("check-and-set parameter did not match")
	}
	f.writes++
	f.patches = append(f.patches, data)
	next := map[string]string{}
	for k, v := range cur.Data {
		next[k] = v
	}
	for k, v := range data {
		next[k] = v
	}
	f.paths[key] = &vault.Secret{Data: next, Version: cur.Version + 1}
	return cur.Version + 1, nil
}

func (f *fakeVault) Metadata(_ context.Context, mount, path string) (*vault.Metadata, error) {
	key := mount + "/" + path
	if f.noMeta {
		return nil, denied("GET", mount+"/metadata/"+path)
	}
	cur := f.paths[key]
	if cur == nil && f.meta[key] == nil {
		return nil, vault.ErrNotFound
	}
	m := &vault.Metadata{Custom: map[string]string{}}
	for k, v := range f.meta[key] {
		m.Custom[k] = v
	}
	if cur != nil {
		m.CurrentVersion, m.Live = cur.Version, !f.deleted[key]
	}
	return m, nil
}

func (f *fakeVault) MergeMetadata(_ context.Context, mount, path string, custom map[string]string) error {
	if f.meta == nil {
		f.meta = map[string]map[string]string{}
	}
	if f.meta[mount+"/"+path] == nil {
		f.meta[mount+"/"+path] = map[string]string{}
	}
	for k, v := range custom {
		if v == "" {
			delete(f.meta[mount+"/"+path], k)
			continue
		}
		f.meta[mount+"/"+path][k] = v
	}
	return nil
}

func (f *fakeVault) Self(context.Context) (string, error) { return "oidc-alice", nil }

type fakePrompt struct {
	answers []string
	secret  []string
	line    []string
	confirm bool
}

func (p *fakePrompt) next() (string, error) {
	if len(p.answers) == 0 {
		return "", errors.New("no more answers")
	}
	a := p.answers[0]
	p.answers = p.answers[1:]
	return a, nil
}

func (p *fakePrompt) Secret(label string) (string, error) {
	p.secret = append(p.secret, label)
	return p.next()
}

func (p *fakePrompt) Line(label string) (string, error) {
	p.line = append(p.line, label)
	return p.next()
}

func (p *fakePrompt) Confirm(string) (bool, error) { return p.confirm, nil }

type harness struct {
	cluster     *fakeCluster
	vault       *fakeVault
	prompt      *fakePrompt
	interactive bool
	out         bytes.Buffer
	err         bytes.Buffer
}

func newHarness(es ...map[string]any) *harness {
	h := &harness{cluster: &fakeCluster{es: map[string]map[string]any{}}, vault: &fakeVault{paths: map[string]*vault.Secret{}, deleted: map[string]bool{}}, prompt: &fakePrompt{}}
	for _, e := range es {
		meta := e["metadata"].(map[string]any)
		h.cluster.es[meta["namespace"].(string)+"/"+meta["name"].(string)] = e
	}
	return h
}

func (h *harness) run(args ...string) int {
	return cli.Run(context.Background(), args, cli.Deps{
		Version:     "test",
		Stdout:      &h.out,
		Stderr:      &h.err,
		Prompt:      h.prompt,
		Interactive: h.interactive,
		Now:         func() time.Time { return now },
		Cluster:     func(cli.ClusterOptions) (cli.Cluster, error) { return h.cluster, nil },
		Vault:       func() (cli.Vault, error) { return h.vault, nil },
	})
}

func externalSecret(name string, ann map[string]string, spec map[string]any) map[string]any {
	a := map[string]any{}
	for k, v := range ann {
		a[k] = v
	}
	if spec == nil {
		spec = map[string]any{"dataFrom": []any{map[string]any{"extract": map[string]any{"key": "apps/" + name}}}}
	}
	if _, ok := spec["secretStoreRef"]; !ok {
		spec["secretStoreRef"] = map[string]any{"kind": "ClusterSecretStore", "name": "vault"}
	}
	return map[string]any{
		"apiVersion": "external-secrets.io/v1",
		"kind":       "ExternalSecret",
		"metadata":   map[string]any{"name": name, "namespace": "apps", "annotations": a},
		"spec":       spec,
	}
}

func registry(extra map[string]string) map[string]any {
	ann := map[string]string{
		"wellhead.dev/origin":                 "provided",
		"wellhead.dev/how":                    "Registry, robot accounts, create one with pull rights.",
		"wellhead.dev/fields":                 "username password",
		"wellhead.dev/plain":                  "username",
		"wellhead.dev/verify":                 "format",
		"wellhead.dev/verify.format.password": "[a-z0-9-]{8,}",
		"wellhead.dev/lifetime":               "30d",
	}
	for k, v := range extra {
		ann[k] = v
	}
	return externalSecret("registry", ann, nil)
}

func TestLintFixtures(t *testing.T) {
	h := newHarness()
	if code := h.run("lint", "../../testdata/policy/pass"); code != 0 {
		t.Fatalf("pass fixtures: exit %d\n%s%s", code, h.out.String(), h.err.String())
	}
	h = newHarness()
	if code := h.run("lint", "../../testdata/policy/fail"); code != 1 {
		t.Fatalf("fail fixtures: exit %d", code)
	}
	for _, id := range []string{"WH001", "WH007", "WH015"} {
		if !strings.Contains(h.out.String(), id+": ") {
			t.Errorf("lint output lacks %s", id)
		}
	}
	h = newHarness()
	if code := h.run("lint", "--store", "elsewhere", "../../testdata/policy/fail"); code != 0 {
		t.Fatalf("--store must leave out other stores: exit %d", code)
	}
}

func TestLintRequirePurpose(t *testing.T) {
	const pass = "../../testdata/policy/pass"
	h := newHarness()
	if code := h.run("lint", "--require-purpose", pass); code != 1 {
		t.Fatalf("exit %d\n%s%s", code, h.out.String(), h.err.String())
	}
	out := h.out.String()
	want := pass + "/rolled-bootstrap.yaml:1: default/rolled-bootstrap: require-purpose: rolled-bootstrap has origin rolled, " +
		"so a person enters it, but has no wellhead.dev/purpose saying what the value is for and what stops working without it\n"
	if !strings.Contains(out, want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}
	for _, name := range []string{"github-app", "provided-property", "preserve-generated"} {
		if !strings.Contains(out, "default/"+name+": require-purpose: ") {
			t.Errorf("%s has no purpose and is not reported:\n%s", name, out)
		}
	}
	for _, name := range []string{"provided-extract", "minted-by-job", "projected-shared"} {
		if strings.Contains(out, "default/"+name+":") {
			t.Errorf("%s must not be reported:\n%s", name, out)
		}
	}
	if !strings.Contains(h.err.String(), "7 ExternalSecrets checked against spec v1alpha1, 4 violations") {
		t.Errorf("got %s", h.err.String())
	}
}

func TestLintRequirePurposeRespectsStoreAndExclude(t *testing.T) {
	const pass = "../../testdata/policy/pass"
	h := newHarness()
	if code := h.run("lint", "--require-purpose", "--store", "elsewhere", pass); code != 0 || h.out.Len() != 0 {
		t.Fatalf("--store must leave out other stores: exit %d\n%s", code, h.out.String())
	}
	h = newHarness()
	if code := h.run("lint", "--require-purpose", "--store", "vault", "--exclude", "github-app.yaml", pass); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if out := h.out.String(); strings.Contains(out, "github-app") || !strings.Contains(out, "default/provided-property: require-purpose: ") {
		t.Fatalf("--exclude must leave out github-app.yaml only:\n%s", out)
	}
}

func TestLintRequirePurposeRefusesABlankPurpose(t *testing.T) {
	dir := t.TempDir()
	es := `apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: vendor
  annotations:
    wellhead.dev/origin: provided
    wellhead.dev/purpose: "  "
    wellhead.dev/how: Vendor console, API tokens.
    wellhead.dev/verify: none
`
	if err := os.WriteFile(filepath.Join(dir, "x.yaml"), []byte(es), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness()
	if code := h.run("lint", dir); code != 0 {
		t.Fatalf("without the flag a blank purpose is no violation: exit %d\n%s", code, h.out.String())
	}
	if code := h.run("lint", "--require-purpose", dir); code != 1 || !strings.Contains(h.out.String(), "vendor: require-purpose: ") {
		t.Fatalf("exit %d\n%s", code, h.out.String())
	}
}

func TestLintUnparsableFileIsAnError(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.yaml"), []byte("a: [b"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness()
	if code := h.run("lint", dir); code != 2 {
		t.Fatalf("exit %d", code)
	}
}

func TestMissingReadsTheVaultNotTheStatus(t *testing.T) {
	minted := externalSecret("db", map[string]string{"wellhead.dev/origin": "minted"}, nil)
	other := externalSecret("cloud", map[string]string{"wellhead.dev/origin": "minted"}, map[string]any{"secretStoreRef": map[string]any{"kind": "SecretStore", "name": "aws"}})
	h := newHarness(registry(nil), minted, other)
	h.vault.paths["kv/apps/registry"] = &vault.Secret{Data: map[string]string{"username": "robot"}, Version: 1}
	if code := h.run("missing"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	out := h.out.String()
	for _, want := range []string{"apps/registry", "kv/apps/registry", "password", "wellhead seed apps/registry", "minted: waiting for the controller"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "robot") {
		t.Error("output shows a value")
	}
	if !strings.Contains(h.err.String(), "not a Vault or OpenBao store") {
		t.Errorf("a skipped store must be reported: %s", h.err.String())
	}
}

func TestMissingVerifyReportsRejectedValues(t *testing.T) {
	h := newHarness(registry(nil))
	h.vault.paths["kv/apps/registry"] = &vault.Secret{Data: map[string]string{"username": "robot", "password": "WRONG PASTE"}, Version: 1}
	if code := h.run("missing"); code != 0 {
		t.Fatalf("without --verify present fields are ok: exit %d", code)
	}
	h.out.Reset()
	if code := h.run("missing", "--verify"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.out.String(), "rejected") || strings.Contains(h.out.String(), "WRONG PASTE") {
		t.Fatalf("got:\n%s", h.out.String())
	}
}

func TestSeedAsksOnlyWhatIsMissingVerifiesWritesAndSyncs(t *testing.T) {
	h := newHarness(registry(nil))
	h.vault.paths["kv/apps/registry"] = &vault.Secret{Data: map[string]string{"username": "robot"}, Version: 4}
	h.prompt.answers = []string{"correct-horse-battery"}
	if code := h.run("seed", "apps/registry"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if len(h.prompt.secret) != 1 || len(h.prompt.line) != 0 || !strings.HasPrefix(h.prompt.secret[0], "password") {
		t.Fatalf("asked secret %v, line %v", h.prompt.secret, h.prompt.line)
	}
	got := h.vault.paths["kv/apps/registry"]
	if got.Version != 5 || got.Data["username"] != "robot" || got.Data["password"] != "correct-horse-battery" {
		t.Fatalf("vault holds %+v", got)
	}
	meta := h.vault.meta["kv/apps/registry"]
	if meta["seeded-by"] != "oidc-alice" || meta["seeded-at"] != "2026-10-27T12:00:00Z" || meta["expires"] != "2026-11-26T12:00:00Z" ||
		meta["seeded-fields"] != "password username" || meta["seeded-version"] != "5" {
		t.Fatalf("metadata %v", meta)
	}
	if len(h.cluster.synced) != 1 {
		t.Fatal("no force-sync")
	}
	if strings.Contains(h.err.String()+h.out.String(), "correct-horse-battery") {
		t.Fatal("a value was printed")
	}
}

func TestSeedShowsThePurposeAboveHow(t *testing.T) {
	const how = "  Registry, robot accounts, create one with pull rights.\n"
	h := newHarness(registry(map[string]string{"wellhead.dev/purpose": "Pulls the app's images;\n  without it new pods do not start."}))
	h.prompt.answers = []string{"robot", "correct-horse-battery"}
	if code := h.run("seed", "--no-sync", "apps/registry"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if want := "apps/registry (provided)\n  Pulls the app's images; without it new pods do not start.\n" + how; !strings.Contains(h.err.String(), want) {
		t.Fatalf("output lacks %q:\n%s", want, h.err.String())
	}
	h = newHarness(registry(nil))
	h.prompt.answers = []string{"robot", "correct-horse-battery"}
	if code := h.run("seed", "--no-sync", "apps/registry"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if want := "apps/registry (provided)\n" + how; !strings.Contains(h.err.String(), want) {
		t.Fatalf("without a purpose nothing may stand above how:\n%s", h.err.String())
	}
}

func TestSeedShowsPlainFieldsWhileTyped(t *testing.T) {
	h := newHarness(registry(nil))
	h.prompt.answers = []string{"robot", "correct-horse-battery"}
	if code := h.run("seed", "--no-sync", "apps/registry"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if len(h.prompt.line) != 1 || !strings.HasPrefix(h.prompt.line[0], "username") {
		t.Fatalf("username must be asked in the open: %v", h.prompt.line)
	}
}

func TestSeedWritesNothingWhenTheCheckRejects(t *testing.T) {
	h := newHarness(registry(nil))
	h.prompt.answers = []string{"robot", "NOT VALID"}
	if code := h.run("seed", "apps/registry"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if h.vault.writes != 0 || len(h.cluster.synced) != 0 {
		t.Fatal("something was written after a rejection")
	}
	if strings.Contains(h.err.String(), "NOT VALID") {
		t.Fatal("the rejected value was printed")
	}
}

func TestSeedGeneratesOrConfirmsAChosenValue(t *testing.T) {
	es := externalSecret("key", map[string]string{
		"wellhead.dev/origin":   "preserve",
		"wellhead.dev/how":      "Leave empty to generate.",
		"wellhead.dev/fields":   "encryption_key",
		"wellhead.dev/generate": "encryption_key",
		"wellhead.dev/verify":   "none",
	}, nil)
	h := newHarness(es)
	h.prompt.answers = []string{""}
	if code := h.run("seed", "apps/key"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if v := h.vault.paths["kv/apps/key"].Data["encryption_key"]; len(v) != 43 {
		t.Fatalf("generated %d characters", len(v))
	}
	h = newHarness(es)
	h.prompt.answers = []string{"chosen-value-1", "chosen-value-2"}
	if code := h.run("seed", "apps/key"); code != 1 || h.vault.writes != 0 {
		t.Fatalf("two different entries must write nothing: exit %d, writes %d", code, h.vault.writes)
	}
}

func TestSeedNeverOverwritesPreserve(t *testing.T) {
	es := externalSecret("key", map[string]string{
		"wellhead.dev/origin": "preserve",
		"wellhead.dev/how":    "At-rest key.",
		"wellhead.dev/fields": "encryption_key",
		"wellhead.dev/verify": "none",
	}, nil)
	h := newHarness(es)
	h.vault.paths["kv/apps/key"] = &vault.Secret{Data: map[string]string{"encryption_key": "k"}, Version: 1}
	if code := h.run("seed", "--rotate", "apps/key"); code != 1 || h.vault.writes != 0 {
		t.Fatalf("exit %d, writes %d", code, h.vault.writes)
	}
}

func TestSeedRefusesMintedAndProjected(t *testing.T) {
	for _, origin := range []string{"minted", "projected"} {
		h := newHarness(externalSecret("x", map[string]string{"wellhead.dev/origin": origin}, nil))
		if code := h.run("seed", "apps/x"); code != 1 || !strings.Contains(h.err.String(), origin) {
			t.Fatalf("%s: exit %d: %s", origin, code, h.err.String())
		}
	}
}

func TestSeedRefusesAnExternalSecretThatBreaksTheSpec(t *testing.T) {
	h := newHarness(externalSecret("x", map[string]string{"wellhead.dev/origin": "provided"}, nil))
	if code := h.run("seed", "apps/x"); code != 1 || !strings.Contains(h.err.String(), "WH003") {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
}

func TestSeedRefusesValuesOnTheCommandLine(t *testing.T) {
	h := newHarness(registry(nil))
	if code := h.run("seed", "apps/registry", "password=hunter2"); code != 2 {
		t.Fatalf("exit %d", code)
	}
	if strings.Contains(h.err.String(), "hunter2") {
		t.Fatal("the value was echoed")
	}
}

func TestSeedReadsAFileField(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), "key.pem")
	if err := os.WriteFile(keyFile, []byte("pem-contents-here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	es := externalSecret("app", map[string]string{
		"wellhead.dev/origin": "provided",
		"wellhead.dev/how":    "GitHub App settings.",
		"wellhead.dev/fields": "app_id private_key",
		"wellhead.dev/plain":  "app_id",
		"wellhead.dev/verify": "none",
	}, nil)
	h := newHarness(es)
	h.prompt.answers = []string{"4242"}
	if code := h.run("seed", "--no-sync", "apps/app", "private_key=@"+keyFile); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if h.vault.paths["kv/apps/app"].Data["private_key"] != "pem-contents-here\n" {
		t.Fatal("file contents not written as is")
	}
	if len(h.prompt.secret) != 0 {
		t.Fatal("a file field was prompted for")
	}
}

func TestSeedNothingMissing(t *testing.T) {
	h := newHarness(registry(nil))
	h.vault.paths["kv/apps/registry"] = &vault.Secret{Data: map[string]string{"username": "robot", "password": "p"}, Version: 1}
	if code := h.run("seed", "apps/registry"); code != 0 || h.vault.writes != 0 {
		t.Fatalf("exit %d", code)
	}
}

func record(fields string, version int) map[string]string {
	return map[string]string{"seeded-fields": fields, "seeded-version": fmt.Sprint(version), "owner": "team-a"}
}

func TestSeedFirstWriteIsCheckAndSetZero(t *testing.T) {
	h := newHarness(registry(nil))
	h.prompt.answers = []string{"robot", "correct-horse-battery"}
	if code := h.run("seed", "--no-sync", "apps/registry"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if len(h.vault.cas) != 1 || h.vault.cas[0] != 0 {
		t.Fatalf("a first write must create with cas 0, not skip check-and-set: sent %v", h.vault.cas)
	}
	meta := h.vault.meta["kv/apps/registry"]
	if meta["seeded-fields"] != "password username" || meta["seeded-version"] != "1" {
		t.Fatalf("field record %v", meta)
	}
}

func TestSeedOverADeletedVersionChecksAndSetsItsNumber(t *testing.T) {
	h := newHarness(registry(nil))
	h.vault.paths["kv/apps/registry"] = &vault.Secret{Data: map[string]string{"username": "old"}, Version: 3}
	h.vault.deleted["kv/apps/registry"] = true
	h.prompt.answers = []string{"robot", "correct-horse-battery"}
	if code := h.run("seed", "--no-sync", "apps/registry"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if len(h.vault.cas) != 1 || h.vault.cas[0] != 3 {
		t.Fatalf("sent %v", h.vault.cas)
	}
}

func TestSeedWithoutReadAccessCreatesAnAbsentPath(t *testing.T) {
	h := newHarness(registry(nil))
	h.vault.noRead = true
	h.prompt.answers = []string{"robot", "correct-horse-battery"}
	if code := h.run("seed", "--no-sync", "apps/registry"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if !strings.Contains(h.err.String(), "no read access to kv/apps/registry") {
		t.Fatalf("the fallback must be said: %s", h.err.String())
	}
	if len(h.vault.cas) != 1 || h.vault.cas[0] != 0 || len(h.vault.patches) != 0 {
		t.Fatalf("cas %v, patches %d", h.vault.cas, len(h.vault.patches))
	}
	meta := h.vault.meta["kv/apps/registry"]
	if meta["seeded-fields"] != "password username" || meta["seeded-version"] != "1" {
		t.Fatalf("field record %v", meta)
	}
}

func TestSeedWithoutReadAccessPatchesOnlyWhatTheRecordLacks(t *testing.T) {
	h := newHarness(registry(nil))
	h.vault.noRead = true
	h.vault.paths["kv/apps/registry"] = &vault.Secret{Data: map[string]string{"username": "robot", "other": "kept"}, Version: 4}
	h.vault.meta = map[string]map[string]string{"kv/apps/registry": record("other username", 4)}
	h.prompt.answers = []string{"correct-horse-battery"}
	if code := h.run("seed", "--no-sync", "apps/registry"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if len(h.prompt.secret) != 1 || len(h.prompt.line) != 0 || !strings.HasPrefix(h.prompt.secret[0], "password") {
		t.Fatalf("asked secret %v, line %v", h.prompt.secret, h.prompt.line)
	}
	if len(h.vault.patches) != 1 || len(h.vault.patches[0]) != 1 || h.vault.cas[0] != 4 {
		t.Fatalf("patches %v, cas %v", h.vault.patches, h.vault.cas)
	}
	got := h.vault.paths["kv/apps/registry"].Data
	if got["username"] != "robot" || got["other"] != "kept" || got["password"] != "correct-horse-battery" {
		t.Fatalf("vault holds %v", got)
	}
	meta := h.vault.meta["kv/apps/registry"]
	if meta["seeded-fields"] != "other password username" || meta["seeded-version"] != "5" || meta["owner"] != "team-a" {
		t.Fatalf("field record %v", meta)
	}
	if !strings.Contains(h.err.String(), "format: accepted") {
		t.Fatalf("the check on the typed field must still run: %s", h.err.String())
	}
}

func TestSeedWriteOnlyFlagNeverReads(t *testing.T) {
	h := newHarness(registry(nil))
	h.prompt.answers = []string{"robot", "correct-horse-battery"}
	if code := h.run("seed", "--write-only", "--no-sync", "apps/registry"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	if h.vault.reads != 0 {
		t.Fatalf("--write-only read the data path %d times", h.vault.reads)
	}
	if strings.Contains(h.err.String(), "no read access") {
		t.Fatal("--write-only must not announce a fallback")
	}
}

func TestSeedWithoutReadAccessRefusesAStaleRecord(t *testing.T) {
	h := newHarness(registry(nil))
	h.vault.noRead = true
	h.vault.paths["kv/apps/registry"] = &vault.Secret{Data: map[string]string{"username": "robot", "other": "kept"}, Version: 4}
	h.vault.meta = map[string]map[string]string{"kv/apps/registry": record("username", 3)}
	if code := h.run("seed", "--no-sync", "apps/registry"); code != 1 || h.vault.writes != 0 {
		t.Fatalf("a stale record must refuse provided without --rotate: exit %d, writes %d", code, h.vault.writes)
	}
	if !strings.Contains(h.err.String(), "--rotate") {
		t.Fatalf("got %s", h.err.String())
	}
	h.err.Reset()
	h.prompt.answers = []string{"robot2", "correct-horse-battery"}
	if code := h.run("seed", "--rotate", "--no-sync", "apps/registry"); code != 0 {
		t.Fatalf("--rotate: exit %d: %s", code, h.err.String())
	}
	got := h.vault.paths["kv/apps/registry"].Data
	if got["other"] != "kept" || got["username"] != "robot2" || len(h.vault.patches) != 1 {
		t.Fatalf("--rotate must patch the asked fields and keep the rest: %v", got)
	}
	if meta := h.vault.meta["kv/apps/registry"]; meta["seeded-version"] != "" || meta["seeded-fields"] != "" || meta["expires"] == "" {
		t.Fatalf("a patch over an unknown field set must leave no record, and keep the new expiry: %v", meta)
	}
	if !strings.Contains(h.err.String(), "field record of kv/apps/registry not updated") {
		t.Fatalf("got %s", h.err.String())
	}
}

func TestSeedWithoutReadAccessNeverOverwritesPreserve(t *testing.T) {
	es := externalSecret("key", map[string]string{
		"wellhead.dev/origin": "preserve",
		"wellhead.dev/how":    "At-rest key.",
		"wellhead.dev/fields": "encryption_key salt",
		"wellhead.dev/verify": "none",
	}, nil)
	h := newHarness(es)
	h.vault.noRead = true
	h.vault.paths["kv/apps/key"] = &vault.Secret{Data: map[string]string{"encryption_key": "k"}, Version: 2}
	if code := h.run("seed", "--no-sync", "apps/key"); code != 1 || h.vault.writes != 0 {
		t.Fatalf("no record: exit %d, writes %d", code, h.vault.writes)
	}
	if !strings.Contains(h.err.String(), "never risks overwriting") || strings.Contains(h.err.String(), "--rotate") {
		t.Fatalf("got %s", h.err.String())
	}
	h.vault.meta = map[string]map[string]string{"kv/apps/key": record("encryption_key", 1)}
	if code := h.run("seed", "--no-sync", "apps/key"); code != 1 || h.vault.writes != 0 {
		t.Fatalf("stale record: exit %d, writes %d", code, h.vault.writes)
	}
	h.vault.meta = map[string]map[string]string{"kv/apps/key": record("encryption_key", 2)}
	h.prompt.answers = []string{"pepper"}
	if code := h.run("seed", "--no-sync", "apps/key"); code != 0 {
		t.Fatalf("current record: exit %d: %s", code, h.err.String())
	}
	if len(h.vault.patches) != 1 || h.vault.patches[0]["salt"] != "pepper" || len(h.vault.patches[0]) != 1 {
		t.Fatalf("only the field the current record lacks may be written: %v", h.vault.patches)
	}
}

func TestSeedWithoutReadAccessReportsACheckOnAnUnreadFieldAsUnknown(t *testing.T) {
	es := externalSecret("registry", map[string]string{
		"wellhead.dev/origin":           "provided",
		"wellhead.dev/how":              "Registry robot account.",
		"wellhead.dev/fields":           "username password",
		"wellhead.dev/plain":            "username",
		"wellhead.dev/verify":           "http",
		"wellhead.dev/verify.http.url":  "https://registry.example.com/v2/",
		"wellhead.dev/verify.http.auth": "basic:username:password",
	}, nil)
	h := newHarness(es)
	h.vault.noRead = true
	h.vault.paths["kv/apps/registry"] = &vault.Secret{Data: map[string]string{"username": "robot"}, Version: 1}
	h.vault.meta = map[string]map[string]string{"kv/apps/registry": record("username", 1)}
	h.prompt.answers = []string{"correct-horse-battery"}
	if code := h.run("seed", "--no-sync", "apps/registry"); code != 1 || h.vault.writes != 0 {
		t.Fatalf("non-interactive: exit %d, writes %d", code, h.vault.writes)
	}
	if !strings.Contains(h.err.String(), "http: unknown: needs username, which wellhead cannot read") || strings.Contains(h.err.String(), "rejected") {
		t.Fatalf("got %s", h.err.String())
	}
	h.err.Reset()
	h.interactive, h.prompt.confirm = true, true
	h.prompt.answers = []string{"correct-horse-battery"}
	if code := h.run("seed", "--no-sync", "apps/registry"); code != 0 || h.vault.writes != 1 {
		t.Fatalf("interactive, confirmed: exit %d, writes %d: %s", code, h.vault.writes, h.err.String())
	}
}

func TestSeedWithoutReadAccessOverADeletedVersionNamesUpdate(t *testing.T) {
	h := newHarness(registry(nil))
	h.vault.noRead, h.vault.noUpdate = true, true
	h.vault.paths["kv/apps/registry"] = &vault.Secret{Data: map[string]string{"username": "old"}, Version: 3}
	h.vault.deleted["kv/apps/registry"] = true
	h.prompt.answers = []string{"robot", "correct-horse-battery"}
	if code := h.run("seed", "--no-sync", "apps/registry"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.err.String(), "needs update") || h.vault.cas[0] != 3 {
		t.Fatalf("cas %v: %s", h.vault.cas, h.err.String())
	}
}

func TestSeedWithoutReadOrMetadataAccessSaysWhatItNeeds(t *testing.T) {
	h := newHarness(registry(nil))
	h.vault.noRead, h.vault.noMeta = true, true
	if code := h.run("seed", "--no-sync", "apps/registry"); code != 2 || !strings.Contains(h.err.String(), "needs read on kv/metadata/apps/registry") {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
}

func TestMissingWithoutReadAccess(t *testing.T) {
	h := newHarness(registry(nil))
	h.vault.noRead = true
	h.vault.paths["kv/apps/registry"] = &vault.Secret{Data: map[string]string{"username": "robot", "password": "p"}, Version: 2}
	if code := h.run("missing"); code != 0 {
		t.Fatalf("unknown must not fail missing: exit %d", code)
	}
	if !strings.Contains(h.out.String(), "unknown") || !strings.Contains(h.out.String(), "no field record") || strings.Contains(h.out.String(), "permission denied") {
		t.Fatalf("got:\n%s", h.out.String())
	}
	if !strings.Contains(h.err.String(), "2 unknown") || !strings.Contains(h.err.String(), "1 paths reported from metadata") {
		t.Fatalf("got %s", h.err.String())
	}
	h.out.Reset()
	h.vault.meta = map[string]map[string]string{"kv/apps/registry": record("username", 2)}
	if code := h.run("missing", "--all"); code != 1 {
		t.Fatalf("a current record that lacks a field is missing: exit %d", code)
	}
	if !strings.Contains(h.out.String(), "version 2, from seeded-fields") || !strings.Contains(h.out.String(), "wellhead seed apps/registry") {
		t.Fatalf("got:\n%s", h.out.String())
	}
	h.out.Reset()
	h.err.Reset()
	h.vault.meta["kv/apps/registry"] = record("password username", 2)
	if code := h.run("missing", "--verify", "--all"); code != 0 {
		t.Fatalf("--verify cannot fail what it cannot read: exit %d", code)
	}
	if !strings.Contains(h.out.String(), "unverified: no read access") || !strings.Contains(h.err.String(), "2 fields not verified") {
		t.Fatalf("got:\n%s%s", h.out.String(), h.err.String())
	}
	h.vault.deleted["kv/apps/registry"] = true
	if code := h.run("missing", "--write-only"); code != 1 {
		t.Fatalf("a deleted current version is missing: exit %d", code)
	}
}

func TestMissingWriteOnlyFlagNeverReads(t *testing.T) {
	h := newHarness(registry(nil))
	if code := h.run("missing", "--write-only"); code != 1 || h.vault.reads != 0 {
		t.Fatalf("exit %d, reads %d", code, h.vault.reads)
	}
}

var update = flag.Bool("update", false, "rewrite golden files")

func TestInventoryJSONMatchesTheGoldenFile(t *testing.T) {
	h := newHarness()
	if code := h.run("inventory", "-o", "json", "../../testdata/inventory/manifests"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	got := strings.ReplaceAll(h.out.String(), "../../testdata/", "testdata/")
	golden := "../../testdata/inventory/inventory.json"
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
	if !strings.Contains(h.err.String(), "7 ExternalSecrets listed, 2 paths without a mount") {
		t.Fatalf("got %s", h.err.String())
	}
}

func TestInventoryFilters(t *testing.T) {
	h := newHarness()
	if code := h.run("inventory", "--origin", "provided", "--origin", "preserve", "-o", "json", "../../testdata/inventory/manifests"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err.String())
	}
	var doc struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}
	if err := json.Unmarshal(h.out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Items) != 3 || doc.Items[0].Name != "session-key" || doc.Items[1].Name != "payments-api" || doc.Items[2].Name != "release-bot" {
		t.Fatalf("got %+v", doc.Items)
	}
	h = newHarness()
	if code := h.run("inventory", "--store", "elsewhere", "../../testdata/inventory/manifests"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	out := h.out.String()
	if !strings.Contains(out, "team-b/legacy-app") || strings.Contains(out, "payments-api") || !strings.Contains(out, "legacy/app") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestInventoryTable(t *testing.T) {
	h := newHarness()
	if code := h.run("inventory", "../../testdata/inventory/manifests"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"team-a/payments-api", "kv", "payments/stripe", "webhook_secret", "(find)", "(generator)", "registry/robot"} {
		if !strings.Contains(h.out.String(), want) {
			t.Errorf("table lacks %q:\n%s", want, h.out.String())
		}
	}
	if head := strings.Fields(strings.SplitN(h.out.String(), "\n", 2)[0]); strings.Join(head, " ") != "EXTERNALSECRET ORIGIN STORE MOUNT KEY FIELD" {
		t.Errorf("table columns %v", head)
	}
	if strings.Contains(h.out.String(), "checkout") {
		t.Errorf("the purpose belongs in the JSON, not in the table:\n%s", h.out.String())
	}
}

func TestInventoryNeedsNoClusterOrVault(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.yaml"), []byte("a: [b"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness()
	code := cli.Run(context.Background(), []string{"inventory", dir}, cli.Deps{Stdout: &h.out, Stderr: &h.err})
	if code != 2 {
		t.Fatalf("an unparsable file must exit 2, got %d", code)
	}
	if code := cli.Run(context.Background(), []string{"inventory", "-o", "yaml", dir}, cli.Deps{Stdout: &h.out, Stderr: &h.err}); code != 2 {
		t.Fatalf("an unknown format must exit 2, got %d", code)
	}
}
