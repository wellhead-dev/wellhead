package playground

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/wellhead-dev/wellhead/internal/kube"
	"github.com/wellhead-dev/wellhead/internal/manifest"
	"github.com/wellhead-dev/wellhead/internal/vault"
)

type memoryVault struct {
	paths map[string]*vault.Secret
	meta  map[string]map[string]string
}

func (v *memoryVault) Read(_ context.Context, mount, path string) (*vault.Secret, error) {
	s, ok := v.paths[mount+"/"+path]
	if !ok {
		return nil, vault.ErrNotFound
	}
	return &vault.Secret{Data: maps.Clone(s.Data), Version: s.Version, Custom: maps.Clone(v.meta[mount+"/"+path])}, nil
}

func (v *memoryVault) store(key string, data map[string]string, version int) (int, error) {
	current := 0
	if s := v.paths[key]; s != nil {
		current = s.Version
	}
	if version != current {
		return 0, errors.New("check-and-set parameter did not match the current version")
	}
	v.paths[key] = &vault.Secret{Data: data, Version: current + 1}
	return current + 1, nil
}

func (v *memoryVault) Write(_ context.Context, mount, path string, data map[string]any, version int) (int, error) {
	next := map[string]string{}
	for k, value := range data {
		next[k], _ = value.(string)
	}
	return v.store(mount+"/"+path, next, version)
}

func (v *memoryVault) Patch(_ context.Context, mount, path string, data map[string]string, version int) (int, error) {
	s, ok := v.paths[mount+"/"+path]
	if !ok {
		return 0, vault.ErrNotFound
	}
	next := maps.Clone(s.Data)
	maps.Copy(next, data)
	return v.store(mount+"/"+path, next, version)
}

func (v *memoryVault) Metadata(_ context.Context, mount, path string) (*vault.Metadata, error) {
	s, ok := v.paths[mount+"/"+path]
	if !ok {
		return nil, vault.ErrNotFound
	}
	custom := maps.Clone(v.meta[mount+"/"+path])
	if custom == nil {
		custom = map[string]string{}
	}
	return &vault.Metadata{Custom: custom, CurrentVersion: s.Version, Live: true}, nil
}

func (v *memoryVault) MergeMetadata(_ context.Context, mount, path string, custom map[string]string) error {
	key := mount + "/" + path
	if v.meta[key] == nil {
		v.meta[key] = map[string]string{}
	}
	for k, value := range custom {
		if value == "" {
			delete(v.meta[key], k)
			continue
		}
		v.meta[key][k] = value
	}
	return nil
}

func (v *memoryVault) Self(context.Context) (string, error) { return "you", nil }

func (v *memoryVault) holds(key, field string) bool {
	s := v.paths["secret/"+key]
	return s != nil && s.Data[field] != ""
}

type memoryCluster struct {
	vault     *memoryVault
	installed []manifest.Document
	synced    map[string]time.Time
}

func (c *memoryCluster) Namespace() string { return namespace }

func (c *memoryCluster) ListExternalSecrets(_ context.Context, ns string) ([]map[string]any, error) {
	var out []map[string]any
	for _, d := range c.installed {
		meta, _ := d.Object["metadata"].(map[string]any)
		if manifest.IsExternalSecret(d.Object) && (ns == "" || meta["namespace"] == ns) {
			out = append(out, d.Object)
		}
	}
	return out, nil
}

func (c *memoryCluster) GetExternalSecret(ctx context.Context, ns, name string) (map[string]any, error) {
	list, _ := c.ListExternalSecrets(ctx, ns)
	for _, es := range list {
		if manifest.Ref(es) == ns+"/"+name {
			return es, nil
		}
	}
	return nil, kube.ErrNotFound
}

func (c *memoryCluster) GetStore(_ context.Context, kind, _, name string) (map[string]any, error) {
	if kind != "ClusterSecretStore" || name != "vault" {
		return nil, kube.ErrNotFound
	}
	return map[string]any{"spec": map[string]any{"provider": map[string]any{
		"vault": map[string]any{"path": "secret", "version": "v2"},
	}}}, nil
}

func (c *memoryCluster) GetWorkload(_ context.Context, kind manifest.WorkloadKind, ns, name string) (map[string]any, error) {
	for _, d := range c.installed {
		if kind.Is(d.Object) && manifest.Ref(d.Object) == ns+"/"+name {
			return d.Object, nil
		}
	}
	return nil, kube.ErrNotFound
}

func (c *memoryCluster) ForceSync(_ context.Context, ns, name string, now time.Time) error {
	c.sync(ns+"/"+name, now)
	return nil
}

func (c *memoryCluster) sync(ref string, now time.Time) {
	if c.ready(ref) {
		c.synced[ref] = now
	}
}

func (c *memoryCluster) WaitReady(_ context.Context, ns, name string, _ time.Time, _ time.Duration) (kube.Condition, error) {
	if !c.ready(ns + "/" + name) {
		return kube.Condition{Status: "False", Reason: "SecretSyncedError", Message: syncError}, nil
	}
	return kube.Condition{Status: "True", Reason: "SecretSynced"}, nil
}

func (c *memoryCluster) ready(ref string) bool {
	switch ref {
	case namespace + "/database":
		return c.vault.holds("shop/database", "username") && c.vault.holds("shop/database", "password")
	case namespace + "/mail":
		return c.vault.holds("shop/mail", "api_key")
	}
	return false
}

type mailProvider struct{}

func (mailProvider) RoundTrip(r *http.Request) (*http.Response, error) {
	status := http.StatusUnauthorized
	if r.Header.Get("Authorization") == "Bearer "+MailKey {
		status = http.StatusOK
	}
	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{}, Body: http.NoBody, Request: r,
	}, nil
}

func quoted(line string) ([]string, error) {
	var words []string
	var word strings.Builder
	var quote rune
	open := false
	flush := func() {
		if open {
			words = append(words, word.String())
			word.Reset()
			open = false
		}
	}
	for _, r := range line {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '\'' || r == '"':
			quote, open = r, true
		case r == ' ' || r == '\t':
			flush()
		case r == '|' || r == '>':
			flush()
			words = append(words, string(r))
		default:
			word.WriteRune(r)
			open = true
		}
	}
	if quote != 0 {
		return nil, errors.New("a quote is not closed")
	}
	flush()
	return words, nil
}
