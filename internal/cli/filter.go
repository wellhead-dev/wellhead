package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/wellhead-dev/wellhead/internal/kube"
	"github.com/wellhead-dev/wellhead/internal/manifest"
	"github.com/wellhead-dev/wellhead/internal/spec"
)

var labelRE = regexp.MustCompile(`^(!)?([A-Za-z0-9][-A-Za-z0-9_./]*)(?:(==|=|!=)([-A-Za-z0-9_.]*))?$`)

type labelTerm struct {
	key, value string
	compare    bool
	not        bool
}

type selectorFlag []labelTerm

func (s *selectorFlag) String() string { return "" }

func (s *selectorFlag) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		m := labelRE.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil || (m[1] != "" && m[3] != "") {
			return fmt.Errorf("%q is not a label selector such as app=shop, app!=shop, app or !app", part)
		}
		*s = append(*s, labelTerm{key: m[2], value: m[4], compare: m[3] != "", not: m[1] != "" || m[3] == "!="})
	}
	return nil
}

func (s *selectorFlag) match(obj map[string]any) bool {
	meta, _ := obj["metadata"].(map[string]any)
	labels, _ := meta["labels"].(map[string]any)
	for _, t := range *s {
		value, has := labels[t.key]
		if t.compare {
			has = has && fmt.Sprint(value) == t.value
		}
		if has == t.not {
			return false
		}
	}
	return true
}

type workloadFlag struct {
	kind manifest.WorkloadKind
	name string
}

func (w *workloadFlag) String() string {
	if w.name == "" {
		return ""
	}
	return strings.ToLower(w.kind.Kind) + "/" + w.name
}

func (w *workloadFlag) Set(v string) error {
	if w.name != "" {
		return errors.New("give one workload")
	}
	var err error
	w.kind, w.name, err = manifest.ParseWorkload(v)
	return err
}

type filter struct {
	stores   multi
	selector selectorFlag
	workload workloadFlag
}

type workloadGetter interface {
	GetWorkload(ctx context.Context, kind manifest.WorkloadKind, ns, name string) (map[string]any, error)
}

func (f *filter) apply(ctx context.Context, items []map[string]any, from workloadGetter, ns string, stderr io.Writer) ([]map[string]any, error) {
	if len(f.stores) > 0 || len(f.selector) > 0 {
		keep := set(f.stores)
		var kept []map[string]any
		for _, es := range items {
			if (len(keep) == 0 || keep[spec.Store(es).Name]) && f.selector.match(es) {
				kept = append(kept, es)
			}
		}
		if len(kept) == 0 {
			return nil, errors.New("no ExternalSecret matches --store and -l")
		}
		items = kept
	}
	if f.workload.name == "" {
		return items, nil
	}
	obj, err := from.GetWorkload(ctx, f.workload.kind, ns, f.workload.name)
	if errors.Is(err, kube.ErrNotFound) {
		return nil, fmt.Errorf("%s: %w", &f.workload, err)
	}
	if err != nil {
		return nil, err
	}
	names := f.workload.kind.Secrets(obj)
	written := map[string]bool{}
	var kept []map[string]any
	for _, es := range items {
		secret := targetSecret(es)
		if namespace(es) != namespace(obj) || !slices.Contains(names, secret) {
			continue
		}
		written[secret] = true
		kept = append(kept, es)
	}
	var others []string
	for _, n := range names {
		if !written[n] {
			others = append(others, n)
		}
	}
	_, _ = fmt.Fprintf(stderr, "%s uses %d Secrets, %d from the ExternalSecrets checked here\n", &f.workload, len(names), len(written))
	if len(others) > 0 {
		_, _ = fmt.Fprintf(stderr, "not from an ExternalSecret checked here: %s\n", strings.Join(others, ", "))
	}
	return kept, nil
}

func targetSecret(es map[string]any) string {
	sp, _ := es["spec"].(map[string]any)
	target, _ := sp["target"].(map[string]any)
	if n, _ := target["name"].(string); n != "" {
		return n
	}
	return name(es)
}
