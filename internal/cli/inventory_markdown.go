package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/wellhead-dev/wellhead/internal/spec"
)

type vaultKey struct {
	title   string
	readers []keyReader
}

type keyReader struct {
	item inventoryItem
	path inventoryPath
}

var keySections = []struct {
	title, intro string
	origins      []spec.Origin
}{
	{"Entered by a person", "", []spec.Origin{spec.Provided, spec.Preserve, spec.Rolled}},
	{"Written by a controller", "A controller in the cluster writes and renews these.", []spec.Origin{spec.Minted}},
	{"Seeded through another ExternalSecret", "The ExternalSecret that seeds these is not in this list.", []spec.Origin{spec.Projected}},
	{"No origin", "These ExternalSecrets have no `wellhead.dev/origin` annotation.", []spec.Origin{""}},
}

func printKeys(w io.Writer, doc inventoryDoc) {
	_, _ = fmt.Fprint(w, "# Keys\n\nMade with `wellhead inventory -o markdown`. To change an entry, change the annotations of its ExternalSecret.\n")
	keys := vaultKeys(doc)
	done := map[*vaultKey]bool{}
	for _, section := range keySections {
		intro := "\n## " + section.title + "\n"
		if section.intro != "" {
			intro += "\n" + section.intro + "\n"
		}
		for _, k := range keys {
			owners, others := k.split(section.origins)
			if done[k] || len(owners) == 0 {
				continue
			}
			done[k] = true
			_, _ = fmt.Fprint(w, intro)
			intro = ""
			printKey(w, k, owners, others)
		}
	}
	printUnlisted(w, doc)
}

func vaultKeys(doc inventoryDoc) []*vaultKey {
	byID := map[string]*vaultKey{}
	var keys []*vaultKey
	for _, it := range doc.Items {
		for _, p := range it.Paths {
			id := storeKey(it.Store.Kind, it.Namespace, it.Store.Name) + "\n" + p.Key
			title := p.Key
			if p.Mount != nil {
				title = strings.Trim(*p.Mount, "/") + "/" + p.Key
				id = it.Store.server + "\n" + title
			}
			k := byID[id]
			if k == nil {
				k = &vaultKey{title: title}
				byID[id] = k
				keys = append(keys, k)
			}
			k.readers = append(k.readers, keyReader{item: it, path: p})
		}
	}
	slices.SortStableFunc(keys, func(a, b *vaultKey) int { return strings.Compare(a.title, b.title) })
	return keys
}

func (k *vaultKey) split(origins []spec.Origin) (owners, others []keyReader) {
	for _, r := range k.readers {
		if slices.Contains(origins, r.origin()) {
			owners = append(owners, r)
		} else {
			others = append(others, r)
		}
	}
	return owners, others
}

func printKey(w io.Writer, k *vaultKey, owners, others []keyReader) {
	_, _ = fmt.Fprintf(w, "\n### %s\n\n", code(k.title))
	line := func(label string, values ...string) {
		seen := map[string]bool{"": true}
		for _, v := range values {
			if !seen[v] {
				seen[v] = true
				_, _ = fmt.Fprintf(w, "- %s: %s\n", label, v)
			}
		}
	}
	each := func(rs []keyReader, f func(keyReader) string) []string {
		var out []string
		for _, r := range rs {
			out = append(out, f(r))
		}
		return out
	}
	text := func(f func(inventoryItem) *string) []string {
		return each(owners, func(r keyReader) string {
			if v := f(r.item); v != nil {
				return prose(*v)
			}
			return ""
		})
	}
	line("Purpose", text(func(i inventoryItem) *string { return i.Purpose })...)
	line("Fields", fieldList(append(slices.Clone(owners), others...)))
	how := text(func(i inventoryItem) *string { return i.How })
	if strings.Join(how, "") == "" && owners[0].origin().ByPerson() {
		how = []string{"not given; add `wellhead.dev/how`"}
	}
	line("Where to get it", how...)
	line("Docs", text(func(i inventoryItem) *string { return i.Docs })...)
	line("Lifetime", text(func(i inventoryItem) *string { return i.Lifetime })...)
	line("Expires", text(func(i inventoryItem) *string { return i.Expires })...)
	line("Renew", each(renewers(owners), keyReader.renew)...)
	line("Store", each(owners, func(r keyReader) string { return code(r.item.Store.Kind + "/" + r.item.Store.Name) })...)
	line("ExternalSecret", each(owners, keyReader.where)...)
	line("Also read by", each(others, keyReader.where)...)
}

func renewers(owners []keyReader) []keyReader {
	var out []keyReader
	covered := map[string]bool{}
	for _, r := range owners {
		fresh := len(out) == 0 || r.path.Whole
		for _, f := range r.path.Fields {
			fresh = fresh || !covered[f]
			covered[f] = true
		}
		if fresh {
			out = append(out, r)
		}
	}
	return out
}

func (r keyReader) origin() spec.Origin {
	if r.item.Origin == nil {
		return ""
	}
	return spec.Origin(*r.item.Origin)
}

func (r keyReader) ref() string {
	if r.item.Namespace == "" {
		return r.item.Name
	}
	return r.item.Namespace + "/" + r.item.Name
}

func (r keyReader) where() string {
	where := code(r.ref()) + " in " + code(r.item.File)
	if !r.item.Applied {
		where += ", not applied to a cluster"
	}
	return where
}

func (r keyReader) renew() string {
	if !r.origin().ByPerson() {
		return ""
	}
	if r.origin() == spec.Preserve {
		return "never; it is entered or generated once and `wellhead seed` does not replace it"
	}
	if r.origin() == spec.Rolled {
		return "a controller does this after the first value"
	}
	if s := r.item.Store; s.Found && (s.KVVersion == nil || *s.KVVersion != "v2") {
		return "by hand; `wellhead seed` writes to Vault and OpenBao KV version 2 only"
	}
	for _, p := range r.item.Paths {
		if len(p.Fields) == 0 {
			return "by hand; `wellhead seed` needs the field names in `wellhead.dev/fields`"
		}
	}
	ref := r.ref()
	if r.item.Namespace == "" {
		ref = "NAMESPACE/" + ref
	}
	if r.item.Applied {
		return code("wellhead seed --rotate " + ref)
	}
	mount := "MOUNT"
	if r.path.Mount != nil {
		mount = *r.path.Mount
	}
	return code(fmt.Sprintf("wellhead seed --rotate -f %s --mount %s=%s %s", r.item.File, r.item.Store.Name, mount, ref))
}

func fieldList(readers []keyReader) string {
	seen := map[string]bool{}
	var out []string
	whole := false
	for _, r := range readers {
		whole = whole || r.path.Whole
		for _, f := range r.path.Fields {
			if !seen[f] {
				seen[f] = true
				out = append(out, code(f))
			}
		}
	}
	if whole {
		out = append(out, "every field at the path")
	}
	return strings.Join(out, ", ")
}

func printUnlisted(w io.Writer, doc inventoryDoc) {
	intro := "\n## Without a path\n\nThese ExternalSecrets also read sources that name no path.\n\n"
	for _, it := range doc.Items {
		if len(it.Unlisted) == 0 {
			continue
		}
		_, _ = fmt.Fprintf(w, "%s- %s: %s\n", intro, keyReader{item: it}.where(), strings.Join(it.Unlisted, ", "))
		intro = ""
	}
}

func code(v string) string {
	fence := "`"
	for strings.Contains(v, fence) {
		fence += "`"
	}
	if len(fence) > 1 {
		return fence + " " + v + " " + fence
	}
	return fence + v + fence
}

func prose(v string) string {
	parts := strings.Split(v, "`")
	for i := range parts {
		if i%2 == 0 || i == len(parts)-1 {
			parts[i] = strings.ReplaceAll(parts[i], "<", "&lt;")
		}
	}
	return strings.Join(parts, "`")
}
