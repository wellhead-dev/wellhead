package vault_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wellhead-dev/wellhead/internal/vault"
)

type kv struct {
	data     map[string]any
	version  int
	custom   map[string]string
	deleted  bool
	deletion string
	requests []string
	bodies   []map[string]any
}

func (k *kv) md() map[string]any {
	md := map[string]any{"version": k.version, "deletion_time": k.deletion, "destroyed": false, "custom_metadata": k.custom}
	if k.deleted {
		md["deletion_time"] = "2026-10-01T00:00:00Z"
	}
	return md
}

func (k *kv) casMatches(w http.ResponseWriter, body map[string]any) bool {
	opts, _ := body["options"].(map[string]any)
	cas, ok := opts["cas"].(float64)
	if !ok || int(cas) != k.version {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"errors":["check-and-set parameter did not match the current version"]}`))
		return false
	}
	return true
}

func (k *kv) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		k.requests = append(k.requests, r.Method+" "+r.URL.Path)
		token := r.Header.Get("X-Vault-Token")
		if token != "root" && (token != "writeonly" || r.Method+" "+r.URL.Path == "GET /v1/kv/data/apps/demo") {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"errors":["1 error occurred:\n\t* permission denied\n\n"]}`))
			return
		}
		var body map[string]any
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		k.bodies = append(k.bodies, body)
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/kv/data/apps/demo":
			if k.version == 0 {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"errors":[]}`))
				return
			}
			data := any(k.data)
			if k.deleted {
				w.WriteHeader(http.StatusNotFound)
				data = nil
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"data": data, "metadata": k.md()}})
		case "POST /v1/kv/data/apps/demo":
			if !k.casMatches(w, body) {
				return
			}
			k.data, k.version, k.deleted = body["data"].(map[string]any), k.version+1, false
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"version": k.version}})
		case "PATCH /v1/kv/data/apps/demo":
			if ct := r.Header.Get("Content-Type"); ct != "application/merge-patch+json" {
				w.WriteHeader(http.StatusUnsupportedMediaType)
				_, _ = w.Write([]byte(`{"errors":["PATCH requires Content-Type of application/merge-patch+json"]}`))
				return
			}
			if k.version == 0 || k.deleted {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if !k.casMatches(w, body) {
				return
			}
			for f, v := range body["data"].(map[string]any) {
				k.data[f] = v
			}
			k.version++
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"version": k.version}})
		case "GET /v1/kv/metadata/apps/demo":
			if k.version == 0 && k.custom == nil {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"errors":[]}`))
				return
			}
			versions := map[string]any{}
			if k.version > 0 {
				versions[fmt.Sprint(k.version)] = k.md()
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"current_version": k.version, "versions": versions, "custom_metadata": k.custom}})
		case "POST /v1/kv/metadata/apps/demo":
			k.custom = map[string]string{}
			for f, v := range body["custom_metadata"].(map[string]any) {
				k.custom[f] = v.(string)
			}
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func client(srv *httptest.Server, token string) *vault.Client {
	return &vault.Client{Addr: srv.URL, Token: token, HTTP: srv.Client()}
}

func TestReadMissingPath(t *testing.T) {
	store := &kv{}
	srv := httptest.NewServer(store.handler(t))
	defer srv.Close()
	if _, err := client(srv, "root").Read(context.Background(), "kv", "apps/demo"); !errors.Is(err, vault.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestReadDeletedVersionIsMissing(t *testing.T) {
	store := &kv{data: map[string]any{"token": "x"}, version: 3, deleted: true}
	srv := httptest.NewServer(store.handler(t))
	defer srv.Close()
	if _, err := client(srv, "root").Read(context.Background(), "kv", "apps/demo"); !errors.Is(err, vault.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestWriteIsCheckAndSet(t *testing.T) {
	store := &kv{data: map[string]any{"username": "robot"}, version: 2}
	srv := httptest.NewServer(store.handler(t))
	defer srv.Close()
	c := client(srv, "root")
	if _, err := c.Write(context.Background(), "kv", "apps/demo", map[string]string{"username": "robot", "password": "p"}, 1); err == nil {
		t.Fatal("a stale version must be refused")
	}
	v, err := c.Write(context.Background(), "kv", "apps/demo", map[string]string{"username": "robot", "password": "p"}, 2)
	if err != nil || v != 3 {
		t.Fatalf("got %d, %v", v, err)
	}
	sec, err := c.Read(context.Background(), "kv", "apps/demo")
	if err != nil || sec.Data["password"] != "p" || sec.Data["username"] != "robot" {
		t.Fatalf("got %v, %v", sec, err)
	}
}

func TestMergeMetadataKeepsOtherKeys(t *testing.T) {
	store := &kv{custom: map[string]string{"owner": "team-a", "seeded-at": "old", "expires": "old"}}
	srv := httptest.NewServer(store.handler(t))
	defer srv.Close()
	if err := client(srv, "root").MergeMetadata(context.Background(), "kv", "apps/demo", map[string]string{"seeded-at": "new", "seeded-by": "alice", "expires": ""}); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.custom["expires"]; ok {
		t.Fatalf("an empty value must remove its key: %v", store.custom)
	}
	if store.custom["owner"] != "team-a" || store.custom["seeded-at"] != "new" || store.custom["seeded-by"] != "alice" {
		t.Fatalf("got %v", store.custom)
	}
}

func TestPermissionDenied(t *testing.T) {
	store := &kv{}
	srv := httptest.NewServer(store.handler(t))
	defer srv.Close()
	_, err := client(srv, "nope").Read(context.Background(), "kv", "apps/demo")
	if !errors.Is(err, vault.ErrPermissionDenied) || errors.Is(err, vault.ErrNotFound) {
		t.Fatalf("want ErrPermissionDenied, got %v", err)
	}
}

func TestReadNotLiveCarriesTheVersionToCheckAndSetAgainst(t *testing.T) {
	store := &kv{}
	srv := httptest.NewServer(store.handler(t))
	defer srv.Close()
	c := client(srv, "root")
	_, err := c.Read(context.Background(), "kv", "apps/demo")
	var nl *vault.NotLiveError
	if !errors.As(err, &nl) || nl.Version != 0 {
		t.Fatalf("absent path: got %v", err)
	}
	store.data, store.version, store.deleted = map[string]any{"token": "x"}, 3, true
	_, err = c.Read(context.Background(), "kv", "apps/demo")
	if !errors.As(err, &nl) || nl.Version != 3 {
		t.Fatalf("deleted version: got %v", err)
	}
	if _, err := c.Write(context.Background(), "kv", "apps/demo", map[string]string{"token": "y"}, nl.Version); err != nil {
		t.Fatalf("writing over the deleted version with its number: %v", err)
	}
}

func TestReadVersionWithAFutureDeletionTimeIsLive(t *testing.T) {
	store := &kv{data: map[string]any{"token": "x"}, version: 2, deletion: "2999-01-01T00:00:00Z"}
	srv := httptest.NewServer(store.handler(t))
	defer srv.Close()
	sec, err := client(srv, "root").Read(context.Background(), "kv", "apps/demo")
	if err != nil || sec.Data["token"] != "x" || sec.Version != 2 {
		t.Fatalf("delete_version_after sets a future deletion_time on a live version: got %v, %v", sec, err)
	}
	m, err := client(srv, "root").Metadata(context.Background(), "kv", "apps/demo")
	if err != nil || !m.Live {
		t.Fatalf("metadata: got %+v, %v", m, err)
	}
}

func TestWriteAlwaysSendsCheckAndSet(t *testing.T) {
	store := &kv{}
	srv := httptest.NewServer(store.handler(t))
	defer srv.Close()
	if _, err := client(srv, "root").Write(context.Background(), "kv", "apps/demo", map[string]string{"a": "1"}, 0); err != nil {
		t.Fatal(err)
	}
	opts, _ := store.bodies[0]["options"].(map[string]any)
	if cas, ok := opts["cas"].(float64); !ok || cas != 0 {
		t.Fatalf("a first write must send cas 0, sent %v", store.bodies[0])
	}
}

func TestPatchWritesOnlyTheNamedFieldsWithoutRead(t *testing.T) {
	store := &kv{data: map[string]any{"username": "robot", "password": "old"}, version: 4}
	srv := httptest.NewServer(store.handler(t))
	defer srv.Close()
	c := client(srv, "writeonly")
	if _, err := c.Read(context.Background(), "kv", "apps/demo"); !errors.Is(err, vault.ErrPermissionDenied) {
		t.Fatalf("the write-only token must not read: %v", err)
	}
	if _, err := c.Patch(context.Background(), "kv", "apps/demo", map[string]string{"password": "new"}, 3); err == nil {
		t.Fatal("a stale version must be refused")
	}
	v, err := c.Patch(context.Background(), "kv", "apps/demo", map[string]string{"password": "new"}, 4)
	if err != nil || v != 5 {
		t.Fatalf("got %d, %v", v, err)
	}
	if store.data["username"] != "robot" || store.data["password"] != "new" {
		t.Fatalf("the field the patch does not name must survive: got %v", store.data)
	}
}

func TestPatchOnADeletedVersionIsNotFound(t *testing.T) {
	store := &kv{data: map[string]any{"a": "1"}, version: 2, deleted: true}
	srv := httptest.NewServer(store.handler(t))
	defer srv.Close()
	if _, err := client(srv, "writeonly").Patch(context.Background(), "kv", "apps/demo", map[string]string{"a": "2"}, 2); !errors.Is(err, vault.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestMetadata(t *testing.T) {
	store := &kv{}
	srv := httptest.NewServer(store.handler(t))
	defer srv.Close()
	c := client(srv, "writeonly")
	if _, err := c.Metadata(context.Background(), "kv", "apps/demo"); !errors.Is(err, vault.ErrNotFound) {
		t.Fatalf("absent path: %v", err)
	}
	store.data, store.version, store.custom = map[string]any{"a": "1"}, 7, map[string]string{"seeded-version": "7"}
	m, err := c.Metadata(context.Background(), "kv", "apps/demo")
	if err != nil || m.CurrentVersion != 7 || !m.Live || m.Custom["seeded-version"] != "7" {
		t.Fatalf("got %+v, %v", m, err)
	}
	store.deleted = true
	m, err = c.Metadata(context.Background(), "kv", "apps/demo")
	if err != nil || m.CurrentVersion != 7 || m.Live {
		t.Fatalf("deleted: got %+v, %v", m, err)
	}
}

func TestReadCarriesCustomMetadata(t *testing.T) {
	store := &kv{data: map[string]any{"token": "x"}, version: 1, custom: map[string]string{"expires": "2027-01-01T00:00:00Z"}}
	srv := httptest.NewServer(store.handler(t))
	defer srv.Close()
	s, err := client(srv, "root").Read(context.Background(), "kv", "apps/demo")
	if err != nil || s.Custom["expires"] != "2027-01-01T00:00:00Z" {
		t.Fatalf("got %+v, %v", s, err)
	}
}
