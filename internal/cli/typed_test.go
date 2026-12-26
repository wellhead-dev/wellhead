package cli_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wellhead-dev/wellhead/internal/cli"
	"github.com/wellhead-dev/wellhead/internal/vault"
)

func TestSeedKeepsTheTypeOfFieldsItDoesNotAsk(t *testing.T) {
	const kept = `"id":12345678901234567890,"none":null,"options":{"region":"eu","tls":true},"port":5432`
	for _, c := range []struct {
		name, held string
		args       []string
	}{
		{"fill a missing field", kept, nil},
		{"rotate", `"api_key":"old",` + kept, []string{"--rotate"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var written struct {
				Data map[string]json.RawMessage `json:"data"`
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /v1/kv/data/apps/app":
					_, _ = io.WriteString(w, `{"data":{"data":{`+c.held+`},"metadata":{"version":4}}}`)
				case "POST /v1/kv/data/apps/app":
					if err := json.NewDecoder(r.Body).Decode(&written); err != nil {
						t.Error(err)
					}
					_, _ = io.WriteString(w, `{"data":{"version":5}}`)
				default:
					_, _ = io.WriteString(w, `{"data":{}}`)
				}
			}))
			defer srv.Close()
			h := newHarness(externalSecret("app", map[string]string{
				"wellhead.dev/origin": "provided",
				"wellhead.dev/how":    "The issuer of the key.",
				"wellhead.dev/verify": "none",
				"wellhead.dev/fields": "api_key",
			}, nil))
			h.prompt.answers = []string{"new"}
			args := append(append([]string{"seed"}, c.args...), "--no-sync", "apps/app")
			code := cli.Run(context.Background(), args, cli.Deps{
				Stdout: &h.out, Stderr: &h.err, Prompt: h.prompt, Now: func() time.Time { return now },
				Cluster: func(cli.ClusterOptions) (cli.Cluster, error) { return h.cluster, nil },
				Vault:   func() (cli.Vault, error) { return &vault.Client{Addr: srv.URL, HTTP: srv.Client()}, nil },
			})
			if code != 0 {
				t.Fatalf("exit %d: %s", code, h.err.String())
			}
			got, err := json.Marshal(written.Data)
			if err != nil {
				t.Fatal(err)
			}
			if want := `{"api_key":"new",` + kept + `}`; string(got) != want {
				t.Fatalf("wrote %s, want %s", got, want)
			}
		})
	}
}
