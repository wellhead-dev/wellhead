package cli

import (
	"fmt"

	"github.com/wellhead-dev/wellhead/internal/manifest"
	"github.com/wellhead-dev/wellhead/internal/policy"
	"github.com/wellhead-dev/wellhead/internal/spec"
)

func lint(args []string, d Deps) (int, error) {
	fs := flags("lint")
	var stores, excludes multi
	fs.Var(&stores, "store", "check only ExternalSecrets on this store name, as the chart's storeNames value does (repeatable)")
	fs.Var(&excludes, "exclude", "leave out paths matching this glob (repeatable)")
	requirePurpose := fs.Bool("require-purpose", false, "also report every ExternalSecret whose value a person enters and that has no wellhead.dev/purpose")
	if code, done := parse(fs, args, d); done {
		return code, nil
	}
	paths := fs.Args()
	if len(paths) == 0 {
		paths = []string{"."}
	}
	pol, err := policy.Load()
	if err != nil {
		return 2, err
	}
	docs, scanErr := manifest.Scan(paths, excludes)
	only := map[string]bool{}
	for _, s := range stores {
		only[s] = true
	}
	checked, violations := 0, 0
	for _, doc := range docs {
		if len(only) > 0 && !only[spec.Store(doc.Object).Name] {
			continue
		}
		checked++
		found := pol.Evaluate(doc.Object)
		if *requirePurpose {
			found = append(found, withoutPurpose(doc.Object)...)
		}
		for _, v := range found {
			violations++
			_, _ = fmt.Fprintf(d.Stdout, "%s:%d: %s: %s\n", doc.Path, doc.Line, doc.Ref(), v.Message)
		}
	}
	_, _ = fmt.Fprintf(d.Stderr, "%d ExternalSecrets checked against spec %s, %d violations\n", checked, pol.SpecVersion, violations)
	if scanErr != nil {
		return 2, scanErr
	}
	if violations > 0 {
		return 1, nil
	}
	return 0, nil
}

func withoutPurpose(obj map[string]any) []policy.Violation {
	s, _ := spec.Parse(spec.Annotations(obj))
	if !s.Origin.ByPerson() || s.Purpose != "" {
		return nil
	}
	return []policy.Violation{{Rule: "require-purpose", Message: fmt.Sprintf("require-purpose: %s has origin %s, "+
		"so a person enters it, but has no wellhead.dev/purpose saying what the value is for and what stops working without it",
		name(obj), s.Origin)}}
}
