package playground_test

import (
	"bytes"
	"context"
	"errors"
	"html"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/wellhead-dev/wellhead/internal/playground"
)

const (
	missing  = "helm template shop ./shop | wellhead missing --mount vault=secret -"
	seed     = "wellhead seed -f shop.yaml --mount vault=secret --missing"
	overview = "wellhead missing --all --mount vault=secret platform"
)

type answers struct {
	list []string
	out  *bytes.Buffer
}

func (a *answers) next(label string, hidden bool) (string, error) {
	if len(a.list) == 0 {
		return "", errors.New("no more answers")
	}
	v := a.list[0]
	a.list = a.list[1:]
	if hidden && v != "" {
		label += " ••••••••"
	}
	a.out.WriteString(label + "\n")
	return v, nil
}

func (a *answers) Secret(label string) (string, error) { return a.next(label+":", true) }
func (a *answers) Line(label string) (string, error)   { return a.next(label+":", false) }
func (a *answers) Confirm(string) (bool, error)        { return false, nil }

type visitor struct {
	t       *testing.T
	session *playground.Session
	out     bytes.Buffer
	answers answers
}

func visit(t *testing.T) *visitor {
	t.Helper()
	t.Chdir(t.TempDir())
	v := &visitor{t: t}
	v.answers.out = &v.out
	at := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	s, err := playground.New("test", &v.out, &v.answers, func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	v.session = s
	return v
}

func (v *visitor) types(line string, code int, want ...string) string {
	v.t.Helper()
	v.out.Reset()
	if got := v.session.Run(context.Background(), line); got != code {
		v.t.Errorf("%s: exit %d, want %d\n%s", line, got, code, v.out.String())
	}
	for _, w := range want {
		if !strings.Contains(v.out.String(), w) {
			v.t.Errorf("%s: output lacks %q:\n%s", line, w, v.out.String())
		}
	}
	return v.out.String()
}

func TestTheStoryOnThePage(t *testing.T) {
	v := visit(t)
	v.types("helm install shop ./shop", 0, "STATUS: deployed")
	v.types("kubectl get pods", 0, "CreateContainerConfigError")
	v.types("kubectl get externalsecret", 0, "SecretSyncedError")
	v.types(missing, 1, "secret/shop/database  password", "secret/shop/mail      api_key")
	v.types("helm template shop ./shop > shop.yaml", 0)

	v.answers.list = []string{"a-long-password", "a-wrong-key"}
	v.types(seed, 1, "format: accepted", "http: rejected", "HTTP 401", "nothing written")
	if s := v.session.State(); !s.Values[1].Present || s.Values[2].Present || s.Pod == "Running" {
		t.Errorf("after a refused key: %+v", s)
	}
	v.answers.list = []string{playground.MailKey}
	v.types(seed, 0, "http: accepted")
	v.types(missing, 0)
	v.types("kubectl get pods", 0, "Running")
	v.types("kubectl get externalsecret", 0, "SecretSynced ")
	if s := v.session.State(); s.Pod != "Running" || !s.Values[2].Present {
		t.Errorf("at the end: %+v", s)
	}
}

func TestThePlatformOverview(t *testing.T) {
	v := visit(t)
	v.types(overview, 0, "expiring", "expires 2027-01-01", "rolled", "minted")
	v.types("wellhead lint platform", 0)
	v.types("wellhead inventory -o markdown platform", 0, "a controller does this after the first value")
	v.types("wellhead seed --rotate -f platform/secrets.yaml --mount vault=secret platform/registry", 1, "never overwrites")
	v.answers.list = []string{"a-new-payments-key"}
	v.types("wellhead seed --rotate -f platform/secrets.yaml --mount vault=secret platform/payments", 0, "wrote api_key")
	if out := v.types(overview, 0); strings.Contains(out, "expiring") {
		t.Errorf("a renewed key still shows as expiring:\n%s", out)
	}
}

func TestShell(t *testing.T) {
	v := visit(t)
	v.types("", 0)
	v.types("ls", 0, "shop/")
	v.types("ls shop/templates", 0, "secrets.yaml")
	v.types("cat shop/Chart.yaml", 0, "name: shop")
	v.types("wellhead", 0, "https://vault.example.com", "wellhead missing")
	v.types("wellhead version", 0, "test")
	v.types("wellhead lint ./shop", 0)
	v.types("wellhead missing", 0)
	v.types("kubectl get pods", 1, "No resources found")
	v.types("rm -rf /", 1, "not in this terminal")
	v.types("cat 'unfinished", 2, "a quote is not closed")
	v.types("| cat", 2, "a command is missing")
	v.types("ls >", 2, "file name")
	v.types("cat ../../etc/nothing", 1, "no such file")
}

func TestThePageOpensWithRealOutput(t *testing.T) {
	page, err := os.ReadFile("../../site/index.html")
	if err != nil {
		t.Fatal(err)
	}
	chart, err := os.ReadFile("shop/templates/secrets.yaml")
	if err != nil {
		t.Fatal(err)
	}
	shown := func(id string) string {
		m := regexp.MustCompile(`(?s)id="` + id + `"[^>]*>(.*?)</code>`).FindSubmatch(page)
		if m == nil {
			t.Fatalf("site/index.html has no code element %s", id)
		}
		return strings.TrimSpace(html.UnescapeString(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(string(m[1]), "")))
	}
	if got := shown("chart"); !strings.HasSuffix(strings.TrimSpace(string(chart)), "---\n"+got) {
		t.Errorf("shop/templates/secrets.yaml does not end with what the page shows:\n%s", got)
	}
	v := visit(t)
	want := map[string]string{}
	run := func(id string, code int, lines ...string) {
		var b strings.Builder
		for _, line := range lines {
			b.WriteString("$ " + line + "\n" + v.types(line, code))
		}
		want[id] = strings.TrimSpace(b.String())
	}
	run("first-run", 1, missing)
	run("overview", 0, overview)
	want["overview"], _, _ = strings.Cut(want["overview"], "\n4 fields")
	run("with", 1, missing)
	v.types("helm template shop ./shop > shop.yaml", 0)
	v.answers.list = []string{"not-the-key"}
	run("refused", 1, "wellhead seed -f shop.yaml --mount vault=secret shop/mail")
	v.answers.list = []string{playground.MailKey}
	run("accepted", 0, "wellhead seed -f shop.yaml --mount vault=secret shop/mail")
	v = visit(t)
	run("without", 0, "helm install shop ./shop", "kubectl get pods", "kubectl get externalsecret")
	v = visit(t)
	v.types("helm install shop ./shop", 0)
	pods := "$ kubectl get pods\n" + v.types("kubectl get pods", 0) + "\n"
	run("live-find", 1, "wellhead missing --namespace shop")
	want["live-find"] = pods + want["live-find"]
	v.answers.list = []string{"a-long-password", playground.MailKey}
	run("live-fill", 0, "wellhead seed --missing --namespace shop")
	run("live-done", 0, "kubectl get pods")
	for id, text := range want {
		if got := shown(id); got != text {
			t.Errorf("%s: the page shows\n%s\nthe terminal prints\n%s", id, got, text)
		}
	}
}
