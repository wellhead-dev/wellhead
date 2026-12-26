package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/wellhead-dev/wellhead/internal/manifest"
	"github.com/wellhead-dev/wellhead/internal/redact"
	"github.com/wellhead-dev/wellhead/internal/spec"
	"github.com/wellhead-dev/wellhead/internal/vault"
	"github.com/wellhead-dev/wellhead/internal/verify"
)

const (
	expiryWarning        = 14 * 24 * time.Hour
	defaultExpiryWarning = "14d"
)

type failOnFlag map[string]bool

func (f failOnFlag) String() string { return strings.Join(sortedKeys(f), ",") }

func (f failOnFlag) Set(v string) error {
	switch v {
	case "expiring":
		f["expired"] = true
	case "expired", "unknown":
	default:
		return fmt.Errorf("%q is not unknown, expiring or expired", v)
	}
	f[v] = true
	return nil
}

type missingDoc struct {
	SpecVersion string          `json:"specVersion"`
	Counts      map[string]int  `json:"counts"`
	Items       []missingItem   `json:"items"`
	NotChecked  []missingReason `json:"notChecked"`
}

type missingItem struct {
	Namespace string  `json:"namespace"`
	Name      string  `json:"name"`
	Origin    *string `json:"origin"`
	Path      string  `json:"path"`
	Field     string  `json:"field"`
	State     string  `json:"state"`
	Detail    string  `json:"detail"`
	Expires   *string `json:"expires"`
}

type missingReason struct {
	Reason          string `json:"reason"`
	ExternalSecrets int    `json:"externalSecrets"`
}

func missingJSON(rows []row, counts, skipped map[string]int, all bool) missingDoc {
	doc := missingDoc{SpecVersion: spec.Version, Counts: map[string]int{}, Items: []missingItem{}, NotChecked: []missingReason{}}
	for _, state := range []string{"missing", "rejected", "unknown", "expired", "expiring", "ok"} {
		doc.Counts[state] = counts[state]
	}
	for _, r := range rows {
		if r.state == "ok" && !all {
			continue
		}
		ns, name, ok := strings.Cut(r.ref, "/")
		if !ok {
			ns, name = "", r.ref
		}
		item := missingItem{Namespace: ns, Name: name, Path: r.path, Field: r.field, State: r.state, Detail: r.detail}
		if r.origin != "-" {
			item.Origin = &r.origin
		}
		if !r.expires.IsZero() {
			at := r.expires.UTC().Format(time.RFC3339)
			item.Expires = &at
		}
		doc.Items = append(doc.Items, item)
	}
	for _, reason := range sortedKeys(skipped) {
		doc.NotChecked = append(doc.NotChecked, missingReason{Reason: reason, ExternalSecrets: skipped[reason]})
	}
	return doc
}

type row struct {
	ref, origin, path, field, state, detail string
	noRead, unverified, badExpiry           bool
	expires                                 time.Time
}

func missing(ctx context.Context, args []string, d Deps, secrets *redact.Set) (int, error) {
	fs := flags("missing")
	ns := fs.String("namespace", "", "only this namespace")
	runVerify := fs.Bool("verify", false, "also run each ExternalSecret's checks on the values that exist and report rejected ones")
	all := fs.Bool("all", false, "list fields that are ok too")
	writeOnly := fs.Bool("write-only", false, "the token may write values but not read them: report from metadata, without a denied read in the audit log")
	var co ClusterOptions
	fs.StringVar(&co.Kubeconfig, "kubeconfig", "", "kubeconfig file")
	fs.StringVar(&co.Context, "context", "", "kubeconfig context")
	mounts := mountFlag{}
	fs.Var(mounts, "mount", "with PATH: STORE=MOUNT, the KV v2 mount of a store the manifests do not include (repeatable)")
	var excludes multi
	fs.Var(&excludes, "exclude", "with PATH: leave out paths matching this glob (repeatable)")
	failOn := failOnFlag{}
	fs.Var(failOn, "fail-on", "also exit 1 on this state: unknown, expiring (which includes expired) or expired (repeatable)")
	within := fs.String("expiring-within", defaultExpiryWarning, "how long before its expiry a value is expiring, such as 36h, 30d or 8w")
	output := fs.String("o", "table", "output format: table or json")
	var only filter
	fs.Var(&only.workload, "for", "only the ExternalSecrets that write a Secret this workload uses: KIND/NAME, such as deploy/shop")
	fs.Var(&only.selector, "l", "only ExternalSecrets with these labels, such as app=shop,tier!=test")
	fs.Var(&only.stores, "store", "only ExternalSecrets on this store name (repeatable)")
	if code, done := parse(fs, args, d); done {
		return code, nil
	}
	if *output != "table" && *output != "json" {
		return 2, fmt.Errorf("-o %q is not table or json", *output)
	}
	warning, err := spec.ParseLifetime(*within)
	if err != nil {
		return 2, fmt.Errorf("--expiring-within %q is not a number of hours, days or weeks, such as 30d", *within)
	}
	offline := fs.NArg() > 0
	if offline && (co.Kubeconfig != "" || co.Context != "") {
		return 2, errors.New("--kubeconfig and --context select a cluster, but a PATH makes missing read manifests instead")
	}
	if !offline && (len(mounts) > 0 || len(excludes) > 0) {
		return 2, errors.New("--mount and --exclude need a PATH to manifests, or - for standard input")
	}
	var items []map[string]any
	var from interface {
		storeGetter
		workloadGetter
	}
	var scanErr error
	seedCommand := seedFrom(fs.Args(), excludes, mounts)
	if offline {
		var m *manifests
		m, scanErr = readManifests(fs.Args(), excludes, *ns, mounts, d.Stdin)
		items, from = m.externalSecrets, m
	} else {
		cluster, err := d.Cluster(co)
		if err != nil {
			return 2, err
		}
		if *ns == "" && only.workload.name != "" {
			*ns = cluster.Namespace()
		}
		items, err = cluster.ListExternalSecrets(ctx, *ns)
		if err != nil {
			return 2, err
		}
		sort.Slice(items, func(i, j int) bool { return manifest.Ref(items[i]) < manifest.Ref(items[j]) })
		from = cluster
	}
	items, err = only.apply(ctx, items, from, *ns, d.Stderr)
	if err != nil {
		return 2, errors.Join(scanErr, err)
	}
	vc, err := d.Vault()
	if err != nil {
		return 2, errors.Join(scanErr, err)
	}
	st := &stores{cluster: from, cache: map[string]storeResult{}}
	unresolved := 0
	var rows []row
	skipped := map[string]int{}
	for _, es := range items {
		vs, reason, err := st.vault(ctx, es)
		var notGiven *storeNotGivenError
		if errors.As(err, &notGiven) {
			skipped[notGiven.Error()]++
			unresolved++
			continue
		}
		if err != nil {
			return 2, err
		}
		if reason != "" {
			skipped[reason]++
			continue
		}
		r, err := check(ctx, d, vc, es, targets(vs, es), *runVerify, *writeOnly, secrets)
		if err != nil {
			return 2, err
		}
		for i := range r {
			r[i] = withExpiry(r[i], d.Now(), warning, offline)
			if offline {
				r[i].detail = seedHint(r[i], seedCommand)
			}
		}
		rows = append(rows, r...)
	}
	for _, reason := range sortedKeys(skipped) {
		_, _ = fmt.Fprintf(d.Stderr, "skipped %d ExternalSecrets: %s\n", skipped[reason], reason)
	}
	counts := map[string]int{}
	noRead := map[string]bool{}
	badExpiry := map[string]bool{}
	unverified := 0
	var table bytes.Buffer
	tw := tabwriter.NewWriter(&table, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "EXTERNALSECRET\tORIGIN\tPATH\tFIELD\tSTATE\tDETAIL")
	for _, r := range rows {
		counts[r.state]++
		if r.noRead {
			noRead[r.path] = true
		}
		if r.badExpiry {
			badExpiry[r.path] = true
		}
		if r.unverified {
			unverified++
		}
		if r.state == "ok" && !*all {
			continue
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", r.ref, r.origin, r.path, r.field, r.state, r.detail)
	}
	_ = tw.Flush()
	if *output == "json" {
		enc := json.NewEncoder(d.Stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(missingJSON(rows, counts, skipped, *all)); err != nil {
			return 2, err
		}
	} else {
		_, _ = d.Stdout.Write(table.Bytes())
	}
	if len(noRead) > 0 {
		_, _ = fmt.Fprintf(d.Stderr, "%d paths reported from metadata: the token cannot read their data\n", len(noRead))
	}
	if len(badExpiry) > 0 {
		_, _ = fmt.Fprintf(d.Stderr, "%d paths have an expires in their custom metadata that is not a date\n", len(badExpiry))
	}
	if unverified > 0 {
		_, _ = fmt.Fprintf(d.Stderr, "%d fields not verified: the token cannot read them\n", unverified)
	}
	_, _ = fmt.Fprintf(d.Stderr, "%d fields: %d missing, %d rejected, %d unknown, %d ok", len(rows), counts["missing"], counts["rejected"], counts["unknown"], counts["ok"])
	for _, state := range []string{"expiring", "expired"} {
		if counts[state] > 0 {
			_, _ = fmt.Fprintf(d.Stderr, ", %d %s", counts[state], state)
		}
	}
	_, _ = fmt.Fprintln(d.Stderr)
	if offline {
		_, _ = fmt.Fprintf(d.Stderr, "%d ExternalSecrets in the manifests, %d not checked\n", len(items), unresolved)
	}
	if scanErr != nil {
		return 2, scanErr
	}
	if unresolved > 0 {
		return 2, nil
	}
	if counts["missing"]+counts["rejected"] > 0 {
		return 1, nil
	}
	for state := range failOn {
		if counts[state] > 0 {
			return 1, nil
		}
	}
	return 0, nil
}

func hint(s spec.Spec, ref string) string {
	switch s.Origin {
	case "":
		return "no wellhead.dev/origin annotation"
	case spec.Minted:
		return "minted: waiting for the controller that writes it"
	case spec.Projected:
		return "projected: seed the ExternalSecret that owns this path"
	default:
		return "wellhead seed " + ref
	}
}

func withExpiry(r row, now time.Time, warning time.Duration, offline bool) row {
	if r.state != "ok" || r.expires.IsZero() || r.expires.Sub(now) >= warning {
		return r
	}
	date := r.expires.UTC().Format(time.DateOnly)
	if r.expires.After(now) {
		r.state, r.detail = "expiring", "expires "+date
	} else {
		r.state, r.detail = "expired", "expired "+date
	}
	if r.origin == string(spec.Provided) && !offline {
		r.detail += "; wellhead seed --rotate " + r.ref
	}
	return r
}

func check(ctx context.Context, d Deps, vc Vault, es map[string]any, ts []target, runVerify, writeOnly bool, secrets *redact.Set) ([]row, error) {
	ref := manifest.Ref(es)
	s, _ := spec.Parse(spec.Annotations(es))
	origin := string(s.Origin)
	if origin == "" {
		origin = "-"
	}
	var rows []row
	values := map[string]string{}
	complete, readAll := true, true
	absent := func(path string, t target, noRead bool) {
		complete = false
		fields := t.fields
		if len(fields) == 0 {
			fields = []string{"*"}
		}
		for _, f := range fields {
			rows = append(rows, row{ref: ref, origin: origin, path: path, field: f, state: "missing", detail: hint(s, ref), noRead: noRead})
		}
	}
	for _, t := range ts {
		path := t.mount + "/" + t.key
		var sec *vault.Secret
		err := vault.ErrPermissionDenied
		if !writeOnly {
			sec, err = vc.Read(ctx, t.mount, t.key)
		}
		if errors.Is(err, vault.ErrPermissionDenied) {
			readAll = false
			r, ok, err := fromMetadata(ctx, vc, ref, origin, s, path, t)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", ref, err)
			}
			if !ok {
				absent(path, t, true)
				continue
			}
			for _, x := range r {
				if x.state != "ok" {
					complete = false
				}
			}
			rows = append(rows, r...)
			continue
		}
		if errors.Is(err, vault.ErrNotFound) {
			absent(path, t, false)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ref, err)
		}
		for _, v := range sec.Data {
			secrets.Add(v)
		}
		for k, v := range sec.Data {
			values[k] = v
		}
		expires, readable := storedExpiry(sec.Custom, sec.Version)
		if len(t.fields) == 0 {
			rows = append(rows, row{ref: ref, origin: origin, path: path, field: "*", state: "ok", detail: fmt.Sprintf("version %d", sec.Version), expires: expires, badExpiry: !readable})
		}
		for _, f := range t.fields {
			if present(sec.Data, f) {
				rows = append(rows, row{ref: ref, origin: origin, path: path, field: f, state: "ok", detail: fmt.Sprintf("version %d", sec.Version), expires: expires, badExpiry: !readable})
				continue
			}
			complete = false
			rows = append(rows, row{ref: ref, origin: origin, path: path, field: f, state: "missing", detail: hint(s, ref)})
		}
	}
	if !runVerify || !complete || len(s.Checks) == 0 || s.Exception() {
		return rows, nil
	}
	if !readAll {
		for i := range rows {
			if rows[i].state == "ok" {
				rows[i].detail += "; unverified: no read access"
				rows[i].unverified = true
			}
		}
		return rows, nil
	}
	var reported time.Time
	for _, c := range s.Checks {
		res := d.Verifiers.Run(ctx, c.Kind, verify.Request{Params: c.Params, Values: values, Now: d.Now()})
		if !res.Expires.IsZero() && (reported.IsZero() || res.Expires.Before(reported)) {
			reported = res.Expires
		}
		detail := secrets.String(c.Kind + ": " + res.Detail)
		switch res.Outcome {
		case verify.Rejected:
			for i := range rows {
				if rows[i].state == "ok" {
					rows[i].state, rows[i].detail = "rejected", detail
				}
			}
		case verify.Unknown:
			for i := range rows {
				if rows[i].state == "ok" {
					rows[i].detail = strings.TrimSpace(rows[i].detail + "; " + detail)
				}
			}
		}
	}
	if !reported.IsZero() {
		for i := range rows {
			rows[i].expires = reported
		}
	}
	return rows, nil
}

func fromMetadata(ctx context.Context, vc Vault, ref, origin string, s spec.Spec, path string, t target) ([]row, bool, error) {
	m, err := vc.Metadata(ctx, t.mount, t.key)
	if errors.Is(err, vault.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !m.Live {
		return nil, false, nil
	}
	expires, readable := storedExpiry(m.Custom, m.CurrentVersion)
	mk := func(f, state, detail string) row {
		return row{expires: expires, badExpiry: !readable, ref: ref, origin: origin, path: path, field: f, state: state, detail: detail, noRead: true}
	}
	if len(t.fields) == 0 {
		return []row{mk("*", "ok", fmt.Sprintf("version %d", m.CurrentVersion))}, true, nil
	}
	rec, ok := currentRecord(m)
	var rows []row
	for _, f := range t.fields {
		switch {
		case !ok:
			rows = append(rows, mk(f, "unknown", "no field record; written outside wellhead or before it kept one"))
		case present(rec, f):
			rows = append(rows, mk(f, "ok", fmt.Sprintf("version %d, from seeded-fields", m.CurrentVersion)))
		default:
			rows = append(rows, mk(f, "missing", hint(s, ref)))
		}
	}
	return rows, true, nil
}
