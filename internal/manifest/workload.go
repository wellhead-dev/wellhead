package manifest

import (
	"fmt"
	"sort"
	"strings"
)

// WorkloadKind is a Kubernetes kind that runs pods, and where the API server serves it.
type WorkloadKind struct {
	Kind     string
	API      string
	Resource string
	template []string
}

var workloadKinds = []struct {
	names []string
	kind  WorkloadKind
}{
	{[]string{"deploy", "deployment", "deployments"}, WorkloadKind{"Deployment", "apps/v1", "deployments", []string{"spec", "template", "spec"}}},
	{[]string{"sts", "statefulset", "statefulsets"}, WorkloadKind{"StatefulSet", "apps/v1", "statefulsets", []string{"spec", "template", "spec"}}},
	{[]string{"ds", "daemonset", "daemonsets"}, WorkloadKind{"DaemonSet", "apps/v1", "daemonsets", []string{"spec", "template", "spec"}}},
	{[]string{"job", "jobs"}, WorkloadKind{"Job", "batch/v1", "jobs", []string{"spec", "template", "spec"}}},
	{[]string{"cj", "cronjob", "cronjobs"}, WorkloadKind{"CronJob", "batch/v1", "cronjobs", []string{"spec", "jobTemplate", "spec", "template", "spec"}}},
	{[]string{"po", "pod", "pods"}, WorkloadKind{"Pod", "v1", "pods", []string{"spec"}}},
}

// ParseWorkload reads KIND/NAME, with the kind written as kubectl takes it.
func ParseWorkload(v string) (WorkloadKind, string, error) {
	kind, name, ok := strings.Cut(v, "/")
	if ok && name != "" && !strings.Contains(name, "/") {
		for _, w := range workloadKinds {
			for _, n := range w.names {
				if strings.EqualFold(kind, n) {
					return w.kind, name, nil
				}
			}
		}
	}
	return WorkloadKind{}, "", fmt.Errorf("%q is not KIND/NAME with a kind of deploy, sts, ds, job, cronjob or pod", v)
}

// IsWorkload reports whether an object is of a kind ParseWorkload knows.
func IsWorkload(obj map[string]any) bool {
	for _, w := range workloadKinds {
		if w.kind.Is(obj) {
			return true
		}
	}
	return false
}

// Is reports whether an object is of this kind.
func (k WorkloadKind) Is(obj map[string]any) bool {
	kind, _ := obj["kind"].(string)
	api, _ := obj["apiVersion"].(string)
	return kind == k.Kind && api == k.API
}

// Secrets names the Secrets the pods of a workload refer to, sorted: environment variables, volumes and image
// pull secrets, of every container. It does not see what a service account adds or a program reads itself.
func (k WorkloadKind) Secrets(obj map[string]any) []string {
	pod := obj
	for _, key := range k.template {
		pod, _ = pod[key].(map[string]any)
	}
	seen := map[string]bool{}
	add := func(v any, key string) {
		m, _ := v.(map[string]any)
		if name, _ := m[key].(string); name != "" {
			seen[name] = true
		}
	}
	for _, list := range []string{"containers", "initContainers", "ephemeralContainers"} {
		for _, c := range objects(pod[list]) {
			for _, e := range objects(c["env"]) {
				from, _ := e["valueFrom"].(map[string]any)
				add(from["secretKeyRef"], "name")
			}
			for _, e := range objects(c["envFrom"]) {
				add(e["secretRef"], "name")
			}
		}
	}
	for _, v := range objects(pod["volumes"]) {
		add(v["secret"], "secretName")
		projected, _ := v["projected"].(map[string]any)
		for _, s := range objects(projected["sources"]) {
			add(s["secret"], "name")
		}
		csi, _ := v["csi"].(map[string]any)
		add(csi["nodePublishSecretRef"], "name")
	}
	for _, s := range objects(pod["imagePullSecrets"]) {
		add(s, "name")
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func objects(v any) []map[string]any {
	list, _ := v.([]any)
	var out []map[string]any
	for _, i := range list {
		if m, ok := i.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}
