package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/wellhead-dev/wellhead/internal/manifest"
)

const stdinArg = "-"

type mountFlag map[string]string

func (m mountFlag) String() string {
	var out []string
	for _, k := range sortedKeys(m) {
		out = append(out, k+"="+m[k])
	}
	return strings.Join(out, ",")
}

func (m mountFlag) Set(v string) error {
	store, mount, ok := strings.Cut(v, "=")
	mount = strings.Trim(mount, "/")
	if !ok || store == "" || mount == "" {
		return fmt.Errorf("%q is not STORE=MOUNT", v)
	}
	m[store] = mount
	return nil
}

type storeNotGivenError struct {
	kind, name string
}

func (e *storeNotGivenError) Error() string {
	return fmt.Sprintf("%s %s is not in the manifests; add its file or pass --mount %s=MOUNT", e.kind, e.name, e.name)
}

type manifests struct {
	externalSecrets []map[string]any
	stores          map[string]map[string]any
	mounts          mountFlag
}

func readManifests(args, excludes []string, ns string, mounts mountFlag, stdin io.Reader) (*manifests, error) {
	keep := func(o map[string]any) bool { return manifest.IsExternalSecret(o) || manifest.IsStore(o) }
	var docs []manifest.Document
	var errs []error
	for _, arg := range args {
		var found []manifest.Document
		var err error
		if arg == stdinArg {
			found, err = readStdin(stdin, keep)
		} else {
			found, err = manifest.ScanFor([]string{arg}, excludes, keep)
		}
		docs = append(docs, found...)
		if err != nil {
			errs = append(errs, err)
		}
	}
	m := &manifests{stores: map[string]map[string]any{}, mounts: mounts}
	for _, doc := range docs {
		obj := doc.Object
		if ns != "" && namespace(obj) == "" {
			if meta, ok := obj["metadata"].(map[string]any); ok {
				meta["namespace"] = ns
			}
		}
		if manifest.IsStore(obj) {
			kind, _ := obj["kind"].(string)
			m.stores[storeKey(kind, namespace(obj), name(obj))] = obj
			continue
		}
		if ns == "" || namespace(obj) == ns {
			m.externalSecrets = append(m.externalSecrets, obj)
		}
	}
	sort.SliceStable(m.externalSecrets, func(i, j int) bool {
		return manifest.Ref(m.externalSecrets[i]) < manifest.Ref(m.externalSecrets[j])
	})
	return m, errors.Join(errs...)
}

func readStdin(r io.Reader, keep func(map[string]any) bool) ([]manifest.Document, error) {
	if r == nil {
		return nil, errors.New("standard input is not available")
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("standard input: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("standard input is empty; did the command before the pipe fail?")
	}
	return manifest.ParseFor("standard input", data, keep)
}

// GetStore returns a store from the manifests, or one that --mount describes.
func (m *manifests) GetStore(_ context.Context, kind, ns, name string) (map[string]any, error) {
	if mount, ok := m.mounts[name]; ok {
		return map[string]any{"spec": map[string]any{"provider": map[string]any{"vault": map[string]any{"path": mount, "version": "v2"}}}}, nil
	}
	if s, ok := m.stores[storeKey(kind, ns, name)]; ok {
		return s, nil
	}
	return nil, &storeNotGivenError{kind: kind, name: name}
}

func onceApplied(r row) string {
	if r.detail != "wellhead seed "+r.ref {
		return r.detail
	}
	if !strings.Contains(r.ref, "/") {
		return "once applied: wellhead seed NAMESPACE/" + r.ref
	}
	return "once applied: " + r.detail
}
