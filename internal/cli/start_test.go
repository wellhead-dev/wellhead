package cli_test

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/wellhead-dev/wellhead/internal/cli"
)

func bare(t *testing.T, change func(*cli.Deps), args ...string) (int, string, string) {
	t.Helper()
	var out, errs bytes.Buffer
	d := cli.Deps{
		Version: "test", Stdout: &out, Stderr: &errs, Interactive: true,
		Cluster: func(cli.ClusterOptions) (cli.Cluster, error) {
			t.Error("contacted the cluster")
			return nil, errors.New("no cluster")
		},
		Vault: func() (cli.Vault, error) {
			t.Error("contacted the vault")
			return nil, errors.New("no vault")
		},
	}
	change(&d)
	code := cli.Run(context.Background(), args, d)
	return code, out.String(), errs.String()
}

func TestStartScreenNamesTheNextStep(t *testing.T) {
	const addr = "https://vault.example.com"
	for name, c := range map[string]struct {
		setup cli.Setup
		want  []string
	}{
		"nothing set":    {cli.Setup{}, []string{"vault      not set", "cluster    not set", "  export VAULT_ADDR=", "  vault login\n"}},
		"no token":       {cli.Setup{VaultAddr: addr, VaultLogin: "bao login"}, []string{addr + ", not logged in", "  bao login\n"}},
		"chart here":     {cli.Setup{VaultAddr: addr, LoggedIn: true, Cluster: "dev", Chart: true}, []string{"vault      " + addr + "\n", "  helm template . | wellhead missing -\n"}},
		"cluster":        {cli.Setup{VaultAddr: addr, LoggedIn: true, Cluster: "dev"}, []string{"cluster    dev\n", "  wellhead missing\n"}},
		"vault only":     {cli.Setup{VaultAddr: addr, LoggedIn: true}, []string{"  helm template my-chart | wellhead missing -\n"}},
		"login in a URL": {cli.Setup{VaultAddr: "https://me:hunter2@vault.example.com/?t=hunter2", LoggedIn: true}, []string{"vault      " + addr + "\n"}},
		"escape codes":   {cli.Setup{Cluster: "dev\x1b[2J\nprod"}, []string{"cluster    dev[2Jprod\n"}},
		"not a URL":      {cli.Setup{VaultAddr: "hunter2", LoggedIn: true}, []string{"set, but not a URL"}},
	} {
		t.Run(name, func(t *testing.T) {
			code, out, errs := bare(t, func(d *cli.Deps) { d.Setup = func() cli.Setup { return c.setup } })
			if code != 0 || errs != "" {
				t.Errorf("exit %d, stderr %q", code, errs)
			}
			for _, w := range c.want {
				if !strings.Contains(out, w) {
					t.Errorf("lacks %q:\n%s", w, out)
				}
			}
			if strings.Contains(out, "hunter2") || strings.Contains(out, "\x1b") {
				t.Errorf("shows a credential, or colour that was not asked for:\n%s", out)
			}
		})
	}
}

func TestStartScreenWithoutSetup(t *testing.T) {
	code, out, _ := bare(t, func(*cli.Deps) {})
	if code != 0 || !strings.Contains(out, "wellhead help COMMAND") || strings.Contains(out, "Your setup") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

func TestColourOnlyAddsEscapes(t *testing.T) {
	_, plain, _ := bare(t, func(*cli.Deps) {})
	_, coloured, _ := bare(t, func(d *cli.Deps) { d.Color = true })
	if coloured == plain || regexp.MustCompile("\x1b\\[[0-9]m").ReplaceAllString(coloured, "") != plain {
		t.Errorf("colour changes the text:\n%q\n%q", plain, coloured)
	}
}

func TestNoCommandInAScriptStaysAnError(t *testing.T) {
	for name, change := range map[string]func(*cli.Deps){
		"no terminal":      func(d *cli.Deps) { d.Interactive = false },
		"CI with terminal": func(d *cli.Deps) { d.CI = true },
	} {
		if code, out, errs := bare(t, change); code != 2 || out != "" || !strings.Contains(errs, "Usage:") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out, errs)
		}
	}
}

func TestCommandHelp(t *testing.T) {
	for _, name := range []string{"missing", "seed", "inventory", "lint"} {
		_, want, _ := bare(t, func(*cli.Deps) {}, "help", name)
		for _, w := range []string{"Examples\n", "Usage\n  wellhead " + name + " ", "Flags\n", "  --exclude"} {
			if !strings.Contains(want, w) {
				t.Errorf("help %s lacks %q:\n%s", name, w, want)
			}
		}
		for _, flag := range []string{"-h", "--help"} {
			if code, out, errs := bare(t, func(*cli.Deps) {}, name, flag); code != 0 || out != want || errs != "" {
				t.Errorf("%s %s: exit %d, stderr %q, and other output than help %s", name, flag, code, errs, name)
			}
		}
		for _, example := range regexp.MustCompile(`(?m)^  .*wellhead `+name+` .*$`).FindAllString(want, -1) {
			for _, flag := range regexp.MustCompile(` --?([a-z][a-z-]*)`).FindAllStringSubmatch(example, -1) {
				if !regexp.MustCompile(`(?m)^  --?` + flag[1] + `( |$)`).MatchString(want) {
					t.Errorf("%q uses a flag that %s does not have", example, name)
				}
			}
		}
	}
}

func TestMistakesPointToHelp(t *testing.T) {
	for _, c := range []struct{ args, want string }{
		{"mising", "did you mean missing?"},
		{"help sed", "did you mean seed?"},
		{"lnit", "did you mean lint?"},
		{"lint --stor x", "wellhead help lint"},
	} {
		if code, out, errs := bare(t, func(*cli.Deps) {}, strings.Fields(c.args)...); code != 2 || out != "" || !strings.Contains(errs, c.want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", c.args, code, out, errs)
		}
	}
	if _, _, errs := bare(t, func(*cli.Deps) {}, "deploy"); strings.Contains(errs, "did you mean") {
		t.Errorf("guesses at a word that is nothing like a command: %q", errs)
	}
}
