package manifest_test

import (
	"reflect"
	"testing"

	"github.com/wellhead-dev/wellhead/internal/manifest"
)

func TestWorkloadSecretsEveryPlace(t *testing.T) {
	const pod = `apiVersion: v1
kind: Pod
metadata: { name: all }
spec:
  imagePullSecrets: [{ name: pull }]
  initContainers:
    - env: [{ name: A, valueFrom: { secretKeyRef: { name: init, key: a } } }]
  containers:
    - env:
        - { name: A, valueFrom: { secretKeyRef: { name: env, key: a } } }
        - { name: B, valueFrom: { configMapKeyRef: { name: settings, key: b } } }
        - { name: C, value: plain }
      envFrom: [{ secretRef: { name: from } }, { configMapRef: { name: settings } }]
    - envFrom: [{ secretRef: { name: from } }]
  ephemeralContainers:
    - envFrom: [{ secretRef: { name: debug } }]
  volumes:
    - secret: { secretName: volume }
    - projected: { sources: [{ secret: { name: projected } }, { configMap: { name: settings } }] }
    - csi: { driver: x, nodePublishSecretRef: { name: csi } }
    - emptyDir: {}
`
	docs, err := manifest.ParseFor("pod", []byte(pod), manifest.IsWorkload)
	if err != nil || len(docs) != 1 {
		t.Fatalf("got %v, %v", docs, err)
	}
	kind, name, err := manifest.ParseWorkload("po/all")
	if err != nil || name != "all" || !kind.Is(docs[0].Object) {
		t.Fatalf("got %+v, %q, %v", kind, name, err)
	}
	want := []string{"csi", "debug", "env", "from", "init", "projected", "pull", "volume"}
	if got := kind.Secrets(docs[0].Object); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := kind.Secrets(map[string]any{}); len(got) != 0 {
		t.Fatalf("got %v from an empty object", got)
	}
}
