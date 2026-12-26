package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/wellhead-dev/wellhead/internal/kube"
	"github.com/wellhead-dev/wellhead/internal/manifest"
	"github.com/wellhead-dev/wellhead/internal/spec"
)

type inventoryDoc struct {
	SpecVersion string          `json:"specVersion"`
	Items       []inventoryItem `json:"items"`
}

type inventoryItem struct {
	Namespace string          `json:"namespace"`
	Name      string          `json:"name"`
	File      string          `json:"file"`
	Line      int             `json:"line"`
	Applied   bool            `json:"applied"`
	Origin    *string         `json:"origin"`
	Purpose   *string         `json:"purpose"`
	How       *string         `json:"how"`
	Docs      *string         `json:"docs"`
	Lifetime  *string         `json:"lifetime"`
	Expires   *string         `json:"expires"`
	Store     inventoryStore  `json:"store"`
	Paths     []inventoryPath `json:"paths"`
	Unlisted  []string        `json:"unlisted"`
}

type inventoryStore struct {
	Kind      string  `json:"kind"`
	Name      string  `json:"name"`
	Found     bool    `json:"found"`
	Vault     *bool   `json:"vault"`
	KVVersion *string `json:"kvVersion"`
	server    string
}

type inventoryPath struct {
	Key    string   `json:"key"`
	Mount  *string  `json:"mount"`
	Fields []string `json:"fields"`
	Whole  bool     `json:"whole"`
}

func inventory(args []string, d Deps) (int, error) {
	fs := flags("inventory")
	var origins, storeNames, excludes multi
	fs.Var(&origins, "origin", "list only ExternalSecrets with this wellhead.dev/origin (repeatable)")
	fs.Var(&storeNames, "store", "list only ExternalSecrets on this store name (repeatable)")
	fs.Var(&excludes, "exclude", "leave out paths matching this glob (repeatable)")
	output := fs.String("o", "table", "output format: table, json or markdown")
	if code, done := parse(fs, args, d); done {
		return code, nil
	}
	if !set([]string{"table", "json", "markdown"})[*output] {
		return 2, fmt.Errorf("-o %q is not table, json or markdown", *output)
	}
	paths := fs.Args()
	if len(paths) == 0 {
		paths = []string{"."}
	}
	docs, scanErr := manifest.ScanFor(paths, excludes, func(o map[string]any) bool {
		return manifest.IsExternalSecret(o) || manifest.IsStore(o)
	})
	stores := map[string]map[string]any{}
	for _, doc := range docs {
		if manifest.IsStore(doc.Object) {
			kind, _ := doc.Object["kind"].(string)
			stores[storeKey(kind, namespace(doc.Object), name(doc.Object))] = doc.Object
		}
	}
	keepOrigin := set(origins)
	keepStore := set(storeNames)
	out := inventoryDoc{SpecVersion: spec.Version, Items: []inventoryItem{}}
	unresolved := 0
	for _, doc := range docs {
		if !manifest.IsExternalSecret(doc.Object) {
			continue
		}
		ref := spec.Store(doc.Object)
		if len(keepStore) > 0 && !keepStore[ref.Name] {
			continue
		}
		ann := spec.Annotations(doc.Object)
		s, badAnnotation := spec.Parse(ann)
		if len(keepOrigin) > 0 && !keepOrigin[string(s.Origin)] {
			continue
		}
		if badAnnotation != nil {
			for _, line := range strings.Split(badAnnotation.Error(), "\n") {
				_, _ = fmt.Fprintf(d.Stderr, "%s:%d: %s: left out: %s\n", doc.Path, doc.Line, doc.Ref(), line)
			}
		}
		item := inventoryItem{
			Namespace: namespace(doc.Object),
			Name:      name(doc.Object),
			File:      doc.Path,
			Line:      doc.Line,
			Applied:   spec.Applied(doc.Object),
			Store:     inventoryStore{Kind: ref.Kind, Name: ref.Name},
			Paths:     []inventoryPath{},
			Unlisted:  spec.Unlisted(doc.Object),
			Origin:    optional(string(s.Origin)),
			Purpose:   optional(s.Purpose),
			How:       optional(s.How),
			Docs:      optional(s.Docs),
		}
		if item.Unlisted == nil {
			item.Unlisted = []string{}
		}
		if s.Lifetime != 0 {
			item.Lifetime = optional(ann[spec.Prefix+"lifetime"])
		}
		if !s.Expires.IsZero() {
			item.Expires = optional(s.Expires.Format(time.DateOnly))
		}
		var mount *string
		vsVersion := ""
		if store, ok := stores[storeKey(ref.Kind, item.Namespace, ref.Name)]; ok {
			item.Store.Found = true
			vs, isVault := kube.Vault(store)
			item.Store.Vault = &isVault
			if isVault {
				item.Store.KVVersion, item.Store.server = &vs.Version, vs.Server
				mount, vsVersion = &vs.Mount, vs.Version
			}
		}
		for _, p := range spec.Paths(doc.Object) {
			ip := inventoryPath{Key: p.Key, Mount: mount, Fields: p.Fields, Whole: p.Whole}
			if ip.Fields == nil {
				ip.Fields = []string{}
			}
			switch {
			case mount != nil && vsVersion == "v2":
				ip.Key = normalise(*mount, p.Key)
			case mount != nil:
				ip.Key = strings.TrimPrefix(strings.TrimPrefix(p.Key, "/"), strings.Trim(*mount, "/")+"/")
			default:
				unresolved++
			}
			item.Paths = append(item.Paths, ip)
		}
		out.Items = append(out.Items, item)
	}
	switch *output {
	case "json":
		enc := json.NewEncoder(d.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			return 2, err
		}
	case "markdown":
		printKeys(d.Stdout, out)
	default:
		printInventory(d, out)
	}
	_, _ = fmt.Fprintf(d.Stderr, "%d ExternalSecrets listed", len(out.Items))
	if unresolved > 0 {
		_, _ = fmt.Fprintf(d.Stderr, ", %d paths without a mount: their store is not a Vault or OpenBao store in the scanned paths", unresolved)
	}
	_, _ = fmt.Fprintln(d.Stderr)
	if scanErr != nil {
		return 2, scanErr
	}
	return 0, nil
}

func printInventory(d Deps, doc inventoryDoc) {
	tw := tabwriter.NewWriter(d.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "EXTERNALSECRET\tORIGIN\tSTORE\tMOUNT\tKEY\tFIELD")
	for _, it := range doc.Items {
		ref := it.Name
		if it.Namespace != "" {
			ref = it.Namespace + "/" + it.Name
		}
		origin := "-"
		if it.Origin != nil {
			origin = *it.Origin
		}
		store := it.Store.Kind + "/" + it.Store.Name
		for _, p := range it.Paths {
			mount := "-"
			if p.Mount != nil {
				mount = *p.Mount
			}
			fields := p.Fields
			if p.Whole {
				fields = append(append([]string(nil), fields...), "*")
			}
			for _, f := range fields {
				_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", ref, origin, store, mount, p.Key, f)
			}
		}
		for _, u := range it.Unlisted {
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t-\t(%s)\t-\n", ref, origin, store, u)
		}
	}
	_ = tw.Flush()
}

func optional(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func storeKey(kind, ns, name string) string {
	if kind == "ClusterSecretStore" {
		return kind + "/" + name
	}
	return ns + "/" + kind + "/" + name
}

func namespace(obj map[string]any) string {
	meta, _ := obj["metadata"].(map[string]any)
	ns, _ := meta["namespace"].(string)
	return ns
}

func name(obj map[string]any) string {
	meta, _ := obj["metadata"].(map[string]any)
	n, _ := meta["name"].(string)
	return n
}

func set(items []string) map[string]bool {
	out := map[string]bool{}
	for _, i := range items {
		out[i] = true
	}
	return out
}
