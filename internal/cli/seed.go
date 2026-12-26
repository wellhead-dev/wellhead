package cli

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/wellhead-dev/wellhead/internal/manifest"
	"github.com/wellhead-dev/wellhead/internal/policy"
	"github.com/wellhead-dev/wellhead/internal/redact"
	"github.com/wellhead-dev/wellhead/internal/spec"
	"github.com/wellhead-dev/wellhead/internal/vault"
	"github.com/wellhead-dev/wellhead/internal/verify"
)

const maxFile = 1 << 20

type pathPlan struct {
	target
	existing   *vault.Secret
	version    int
	writeOnly  bool
	metaExists bool
	live       bool
	recorded   map[string]string
	ask        []string
}

type seedOptions struct {
	rotate, writeOnly, noSync bool
	named                     []string
	files                     map[string]string
	timeout                   time.Duration
}

type seeder struct {
	d       Deps
	vault   Vault
	cluster Cluster
	stores  *stores
	policy  *policy.Policy
	secrets *redact.Set
	seedOptions
}

func seed(ctx context.Context, args []string, d Deps, secrets *redact.Set) (int, error) {
	fs := flags("seed")
	var o seedOptions
	fs.BoolVar(&o.rotate, "rotate", false, "ask for every field again, not only the missing ones (refused for preserve and rolled)")
	var named, from, excludes multi
	fs.Var(&named, "field", "with --rotate: ask for this field only and keep the others as they are (repeatable)")
	all := fs.Bool("missing", false, "seed every ExternalSecret that lacks a value a person enters, instead of one NAMESPACE/NAME")
	ns := fs.String("namespace", "", "with --missing: only this namespace")
	fs.Var(&from, "f", "read the ExternalSecrets from the manifests at this `path` instead of the cluster, and do not sync (repeatable)")
	mounts := mountFlag{}
	fs.Var(mounts, "mount", "with -f: STORE=MOUNT, the KV v2 mount of a store the manifests do not include (repeatable)")
	fs.Var(&excludes, "exclude", "with -f: leave out paths matching this glob (repeatable)")
	fs.BoolVar(&o.noSync, "no-sync", false, "do not force External Secrets Operator to sync afterwards")
	fs.DurationVar(&o.timeout, "timeout", 2*time.Minute, "how long to wait for the ExternalSecret to become Ready")
	fs.BoolVar(&o.writeOnly, "write-only", false, "the token may write values but not read them: decide from metadata and write only the asked fields, without a denied read in the audit log")
	var co ClusterOptions
	fs.StringVar(&co.Kubeconfig, "kubeconfig", "", "kubeconfig file")
	fs.StringVar(&co.Context, "context", "", "kubeconfig context")
	if code, done := parse(fs, args, d); done {
		return code, nil
	}
	o.named = named
	switch {
	case *all && o.rotate:
		return 2, errors.New("--missing fills only what is absent; --rotate takes one NAMESPACE/NAME")
	case *all && fs.NArg() > 0:
		return 2, errors.New("--missing takes no NAMESPACE/NAME and no FIELD=@FILE; seed an ExternalSecret that needs a file by its name")
	case !*all && *ns != "":
		return 2, errors.New("--namespace goes with --missing; one ExternalSecret is named as NAMESPACE/NAME")
	case !*all && fs.NArg() < 1:
		return 2, errors.New("seed needs NAMESPACE/NAME, or --missing for every ExternalSecret that lacks a value")
	case len(o.named) > 0 && !o.rotate:
		return 2, errors.New("--field goes with --rotate: it names the fields to replace")
	case len(from) > 0 && (co.Kubeconfig != "" || co.Context != ""):
		return 2, errors.New("--kubeconfig and --context select a cluster, but -f makes seed read manifests instead")
	case len(from) == 0 && (len(mounts) > 0 || len(excludes) > 0):
		return 2, errors.New("--mount and --exclude need -f with a path to manifests")
	case slices.Contains(from, stdinArg):
		return 2, errors.New("seed asks for values on standard input, so it cannot read manifests there; write them to a file and pass -f FILE")
	}
	name := ""
	if !*all {
		var err error
		if *ns, name, err = splitRef(fs.Arg(0)); err != nil {
			return 2, err
		}
		if o.files, err = fileArgs(fs.Args()[1:]); err != nil {
			return 2, err
		}
	}
	s := &seeder{d: d, secrets: secrets, seedOptions: o}
	var err error
	if s.policy, err = policy.Load(); err != nil {
		return 2, err
	}
	var found *manifests
	var scanErr error
	if len(from) > 0 {
		found, scanErr = readManifests(from, excludes, *ns, mounts, nil)
		s.stores = &stores{cluster: found, cache: map[string]storeResult{}}
	} else {
		if s.cluster, err = d.Cluster(co); err != nil {
			return 2, err
		}
		s.stores = &stores{cluster: s.cluster, cache: map[string]storeResult{}}
	}
	if s.vault, err = d.Vault(); err != nil {
		return 2, err
	}
	if *all {
		var items []map[string]any
		if found != nil {
			items = found.externalSecrets
		} else if items, err = s.cluster.ListExternalSecrets(ctx, *ns); err != nil {
			return 2, err
		}
		sort.SliceStable(items, func(i, j int) bool { return manifest.Ref(items[i]) < manifest.Ref(items[j]) })
		code, err := s.missing(ctx, items)
		if scanErr != nil {
			return 2, errors.Join(err, scanErr)
		}
		return code, err
	}
	var es map[string]any
	if found != nil {
		if es, err = found.one(*ns, name); err != nil {
			return 2, errors.Join(err, scanErr)
		}
		if scanErr != nil {
			_, _ = fmt.Fprintf(d.Stderr, "warning: %v\n", scanErr)
		}
	} else if es, err = s.cluster.GetExternalSecret(ctx, *ns, name); err != nil {
		return 2, fmt.Errorf("ExternalSecret %s/%s: %w", *ns, name, err)
	}
	wrote, code, err := s.one(ctx, es)
	if err != nil || !wrote {
		if err == nil {
			_, _ = fmt.Fprintf(d.Stderr, "%s: the vault already holds every field it reads\n", manifest.Ref(es))
		}
		return code, err
	}
	offerDelete(d, o.files)
	if s.cluster == nil {
		_, _ = fmt.Fprintln(d.Stderr, "  not synced: seed read the manifests, not the cluster")
		return 0, nil
	}
	if o.noSync {
		return 0, nil
	}
	since := d.Now()
	if err := forceSync(ctx, s.cluster, *ns, name, since); err != nil {
		return 1, err
	}
	if err := waitReady(ctx, d, s.cluster, *ns, name, since, o.timeout); err != nil {
		return 1, err
	}
	return 0, nil
}

func (m *manifests) one(ns, name string) (map[string]any, error) {
	var out []map[string]any
	for _, es := range m.externalSecrets {
		if manifest.Ref(es) == ns+"/"+name {
			out = append(out, es)
		}
	}
	switch len(out) {
	case 0:
		return nil, fmt.Errorf("ExternalSecret %s/%s is not in the manifests", ns, name)
	case 1:
		return out[0], nil
	}
	return nil, fmt.Errorf("ExternalSecret %s/%s is in the manifests %d times; render them first, or leave the others out with --exclude", ns, name, len(out))
}

func (s *seeder) one(ctx context.Context, es map[string]any) (bool, int, error) {
	d, ref := s.d, manifest.Ref(es)
	if vs := s.policy.Evaluate(es); len(vs) > 0 {
		for _, v := range vs {
			_, _ = fmt.Fprintln(d.Stderr, v.Message)
		}
		return false, 1, fmt.Errorf("%s does not meet spec %s; fix its annotations first", ref, s.policy.SpecVersion)
	}
	sp, err := spec.Parse(spec.Annotations(es))
	if err != nil {
		return false, 1, err
	}
	switch sp.Origin {
	case spec.Minted:
		return false, 1, fmt.Errorf("%s is minted: a controller in the cluster writes it, not a person", ref)
	case spec.Projected:
		return false, 1, fmt.Errorf("%s is projected: seed the ExternalSecret that owns its path", ref)
	}
	if s.rotate && (sp.Origin == spec.Preserve || sp.Origin == spec.Rolled) {
		return false, 1, fmt.Errorf("%s is %s; wellhead never overwrites it", ref, sp.Origin)
	}
	if reads := spec.FieldsOf(es); len(reads) > 0 {
		for _, f := range s.named {
			if !slices.Contains(reads, f) {
				return false, 2, fmt.Errorf("--field takes a field %s reads: %s", ref, strings.Join(reads, ", "))
			}
		}
	}
	vs, reason, err := s.stores.vault(ctx, es)
	if err != nil {
		return false, 2, err
	}
	if reason != "" {
		return false, 1, fmt.Errorf("%s: %s", ref, reason)
	}
	var plans []*pathPlan
	asked := 0
	for _, t := range targets(vs, es) {
		if len(t.fields) == 0 {
			return false, 1, fmt.Errorf("%s reads all of %s/%s; list its fields in wellhead.dev/fields", ref, t.mount, t.key)
		}
		p, code, err := s.plan(ctx, t, sp, ref)
		if err != nil {
			return false, code, err
		}
		asked += len(p.ask)
		plans = append(plans, p)
	}
	if asked == 0 {
		return false, 0, nil
	}
	for f := range s.files {
		if !wanted(plans, f) {
			return false, 2, fmt.Errorf("%s=@... names a field %s does not need", f, ref)
		}
	}
	_, _ = fmt.Fprintf(d.Stderr, "%s (%s)\n", ref, sp.Origin)
	if sp.Purpose != "" {
		_, _ = fmt.Fprintf(d.Stderr, "  %s\n", sp.Purpose)
	}
	if sp.How != "" {
		_, _ = fmt.Fprintf(d.Stderr, "  %s\n", sp.How)
	}
	if sp.Docs != "" {
		_, _ = fmt.Fprintf(d.Stderr, "  %s\n", sp.Docs)
	}
	newValues := map[string]map[string]string{}
	for _, p := range plans {
		newValues[p.key] = map[string]string{}
		for _, f := range p.ask {
			v, err := ask(d, sp, p, f, s.files)
			if err != nil {
				return false, 1, err
			}
			s.secrets.Add(v)
			newValues[p.key][f] = v
		}
	}
	all := map[string]string{}
	unread := map[string]bool{}
	for _, p := range plans {
		if p.existing != nil {
			for k, v := range p.existing.Data {
				all[k] = v
			}
		}
		if p.writeOnly {
			for _, f := range p.fields {
				unread[f] = true
			}
		}
	}
	for _, p := range plans {
		for k, v := range newValues[p.key] {
			all[k] = v
			delete(unread, k)
		}
	}
	expires, err := runChecks(ctx, d, sp, all, unread, s.secrets)
	if err != nil {
		return false, 1, err
	}
	who := d.SeededBy
	if who == "" {
		if n, err := s.vault.Self(ctx); err == nil && n != "" {
			who = n
		} else {
			who = os.Getenv("USER")
		}
	}
	now := d.Now().UTC()
	for _, p := range plans {
		if len(newValues[p.key]) == 0 {
			continue
		}
		ver, known, err := p.write(ctx, s.vault, newValues[p.key])
		if err != nil {
			return false, 1, fmt.Errorf("write %s/%s: %w; nothing more written", p.mount, p.key, err)
		}
		meta := map[string]string{"seeded-by": who, "seeded-at": now.Format(time.RFC3339), recordFields: "", recordVersion: ""}
		if !expires.IsZero() {
			meta[recordExpires] = expires.UTC().Format(time.RFC3339)
		} else if len(p.ask) == len(p.fields) {
			meta[recordExpires] = ""
		}
		if known == nil {
			_, _ = fmt.Fprintf(d.Stderr, "  field record of %s/%s not updated: wellhead cannot read its other fields\n", p.mount, p.key)
		} else if rec, err := fieldRecord(known, ver); err != nil {
			_, _ = fmt.Fprintf(d.Stderr, "  warning: no field record for %s/%s: %v\n", p.mount, p.key, err)
		} else {
			for k, v := range rec {
				meta[k] = v
			}
		}
		if err := s.vault.MergeMetadata(ctx, p.mount, p.key, meta); err != nil {
			_, _ = fmt.Fprintf(d.Stderr, "  warning: wrote %s/%s but not its custom metadata: %v\n", p.mount, p.key, s.secrets.Error(err))
		}
		_, _ = fmt.Fprintf(d.Stderr, "  wrote %s to %s/%s (version %d)\n", strings.Join(sortedKeys(newValues[p.key]), ", "), p.mount, p.key, ver)
	}
	return true, 0, nil
}

func (s *seeder) plan(ctx context.Context, t target, sp spec.Spec, ref string) (*pathPlan, int, error) {
	p := &pathPlan{target: t, writeOnly: s.writeOnly}
	if !s.writeOnly {
		sec, err := s.vault.Read(ctx, t.mount, t.key)
		var notLive *vault.NotLiveError
		switch {
		case err == nil:
			p.existing, p.version = sec, sec.Version
			for _, v := range sec.Data {
				s.secrets.Add(v)
			}
		case errors.As(err, &notLive):
			p.version = notLive.Version
		case errors.Is(err, vault.ErrNotFound):
		case errors.Is(err, vault.ErrPermissionDenied):
			p.writeOnly = true
			_, _ = fmt.Fprintf(s.d.Stderr, "  no read access to %s/%s; deciding from its metadata and writing only the asked fields\n", t.mount, t.key)
		default:
			return nil, 2, err
		}
	}
	if p.writeOnly {
		if code, err := p.fromMetadata(ctx, s.vault, sp, ref, s.rotate); err != nil {
			return nil, code, err
		}
	}
	have := p.recorded
	if p.existing != nil {
		have = p.existing.Data
	}
	for _, f := range t.fields {
		if len(s.named) > 0 && !slices.Contains(s.named, f) {
			continue
		}
		if s.rotate || have == nil || !present(have, f) {
			p.ask = append(p.ask, f)
		}
	}
	return p, 0, nil
}

func (p *pathPlan) fromMetadata(ctx context.Context, vc Vault, s spec.Spec, ref string, rotate bool) (int, error) {
	path := p.mount + "/" + p.key
	m, err := vc.Metadata(ctx, p.mount, p.key)
	switch {
	case errors.Is(err, vault.ErrNotFound):
		return 0, nil
	case errors.Is(err, vault.ErrPermissionDenied):
		return 2, fmt.Errorf("%s: the token reads neither its data nor its metadata; seeding without reading values needs read on %s/metadata/%s", path, p.mount, p.key)
	case err != nil:
		return 2, err
	}
	p.metaExists, p.version, p.live = true, m.CurrentVersion, m.Live
	if !m.Live {
		return 0, nil
	}
	if rec, ok := currentRecord(m); ok {
		p.recorded = rec
		return 0, nil
	}
	if rotate {
		return 0, nil
	}
	why := fmt.Sprintf("%s: the token cannot read it and its version %d has no field record from wellhead, so wellhead cannot tell which fields it holds", path, m.CurrentVersion)
	if s.Origin == spec.Provided {
		return 1, fmt.Errorf("%s; pass --rotate to write every field %s reads", why, ref)
	}
	return 1, fmt.Errorf("%s, and %s is %s, which wellhead never risks overwriting; seed it with a token that can read %s/data/%s", why, ref, s.Origin, p.mount, p.key)
}

func (p *pathPlan) write(ctx context.Context, vc Vault, values map[string]string) (int, []string, error) {
	switch {
	case p.existing != nil:
		data := anyValues(p.existing.Data)
		for k, v := range p.existing.Typed {
			data[k] = v
		}
		for k, v := range values {
			data[k] = v
		}
		ver, err := vc.Write(ctx, p.mount, p.key, data, p.version)
		return ver, sortedKeys(data), err
	case p.live:
		ver, err := vc.Patch(ctx, p.mount, p.key, values, p.version)
		if p.recorded == nil {
			return ver, nil, err
		}
		known := map[string]string{}
		for k := range p.recorded {
			known[k] = ""
		}
		for k := range values {
			known[k] = ""
		}
		return ver, sortedKeys(known), err
	}
	ver, err := vc.Write(ctx, p.mount, p.key, anyValues(values), p.version)
	if p.writeOnly && errors.Is(err, vault.ErrPermissionDenied) {
		need := "create"
		if p.metaExists {
			need = "update, because the path keeps metadata without a live version (deleted, destroyed or made by a metadata write)"
		}
		err = fmt.Errorf("%w; writing it needs %s on %s/data/%s", err, need, p.mount, p.key)
	}
	return ver, sortedKeys(values), err
}

func fileArgs(args []string) (map[string]string, error) {
	out := map[string]string{}
	for _, a := range args {
		f, path, ok := strings.Cut(a, "=@")
		if !ok || f == "" || path == "" {
			return nil, errors.New("values never go on the command line: pass FIELD=@FILE, or type the value when asked")
		}
		out[f] = path
	}
	return out, nil
}

func wanted(plans []*pathPlan, f string) bool {
	for _, p := range plans {
		for _, a := range p.ask {
			if a == f {
				return true
			}
		}
	}
	return false
}

func ask(d Deps, s spec.Spec, p *pathPlan, f string, files map[string]string) (string, error) {
	label := fmt.Sprintf("%s for %s/%s", f, p.mount, p.key)
	if path, ok := files[f]; ok {
		return readFile(path)
	}
	var v string
	var err error
	if s.Plain[f] {
		v, err = d.Prompt.Line(label)
	} else {
		v, err = d.Prompt.Secret(label)
	}
	if err != nil {
		return "", err
	}
	if s.Generate[f] {
		if v == "" {
			return generate()
		}
		again, err := d.Prompt.Secret(label + ", again")
		if err != nil {
			return "", err
		}
		if again != v {
			return "", fmt.Errorf("the two entries for %s differ; nothing written", f)
		}
		return v, nil
	}
	if v == "" {
		return "", fmt.Errorf("%s is empty; nothing written (for a multi-line value pass %s=@FILE)", f, f)
	}
	return v, nil
}

func readFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}
	if info.Size() > maxFile {
		return "", fmt.Errorf("%s is larger than 1 MiB", path)
	}
	f, err := os.Open(path) //nolint:gosec // the person names the file on purpose
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxFile))
	if err != nil {
		return "", err
	}
	if len(b) == 0 {
		return "", fmt.Errorf("%s is empty; nothing written", path)
	}
	return string(b), nil
}

func generate() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func runChecks(ctx context.Context, d Deps, s spec.Spec, values map[string]string, unread map[string]bool, secrets *redact.Set) (time.Time, error) {
	var expires time.Time
	for _, c := range s.Checks {
		var needs []string
		for _, f := range verify.Fields(c.Kind, c.Params) {
			if unread[f] {
				needs = append(needs, f)
			}
		}
		res := verify.Result{Outcome: verify.Unknown, Detail: fmt.Sprintf("needs %s, which wellhead cannot read", strings.Join(needs, ", "))}
		if len(needs) == 0 {
			res = d.Verifiers.Run(ctx, c.Kind, verify.Request{Params: c.Params, Values: values, Now: d.Now()})
		}
		_, _ = fmt.Fprintf(d.Stderr, "  %s: %s: %s\n", c.Kind, res.Outcome, secrets.String(res.Detail))
		switch res.Outcome {
		case verify.Rejected:
			return expires, errors.New("rejected; nothing written")
		case verify.Unknown:
			if !d.Interactive {
				return expires, errors.New("the check could not decide; nothing written")
			}
			ok, err := d.Prompt.Confirm("The check could not decide. Write anyway?")
			if err != nil {
				return expires, err
			}
			if !ok {
				return expires, errors.New("declined; nothing written")
			}
		}
		if !res.Expires.IsZero() && (expires.IsZero() || res.Expires.Before(expires)) {
			expires = res.Expires
		}
	}
	if expires.IsZero() && !s.Expires.IsZero() {
		expires = s.Expires
	}
	if expires.IsZero() && s.Lifetime > 0 {
		expires = d.Now().Add(s.Lifetime)
	}
	if !expires.IsZero() && expires.Sub(d.Now()) < expiryWarning {
		_, _ = fmt.Fprintf(d.Stderr, "  warning: this value expires %s\n", expires.Format(time.DateOnly))
	}
	return expires, nil
}

func offerDelete(d Deps, files map[string]string) {
	if !d.Interactive {
		return
	}
	for _, f := range sortedKeys(files) {
		path := files[f]
		ok, err := d.Prompt.Confirm(fmt.Sprintf("Delete %s now that the vault holds it?", path))
		if err != nil || !ok {
			continue
		}
		if err := os.Remove(path); err != nil {
			_, _ = fmt.Fprintf(d.Stderr, "  could not delete %s: %v\n", path, err)
		}
	}
}

func forceSync(ctx context.Context, cluster Cluster, ns, name string, now time.Time) error {
	if err := cluster.ForceSync(ctx, ns, name, now); err != nil {
		return fmt.Errorf("force-sync %s/%s: %w", ns, name, err)
	}
	return nil
}

func waitReady(ctx context.Context, d Deps, cluster Cluster, ns, name string, since time.Time, timeout time.Duration) error {
	wctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cond, err := cluster.WaitReady(wctx, ns, name, since, d.PollEvery)
	if err != nil {
		return fmt.Errorf("%s/%s is not Ready after %s (%s: %s)", ns, name, timeout, cond.Reason, cond.Message)
	}
	_, _ = fmt.Fprintf(d.Stderr, "  %s/%s is Ready\n", ns, name)
	return nil
}

func anyValues(m map[string]string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
