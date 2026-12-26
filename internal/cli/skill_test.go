package cli_test

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"

	yaml "go.yaml.in/yaml/v3"

	"github.com/wellhead-dev/wellhead/internal/cli"
)

func TestSkillMatchesTheCLI(t *testing.T) {
	raw, err := os.ReadFile("../../skills/wellhead/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(string(raw), "---\n", 3)
	if len(parts) != 3 || parts[0] != "" {
		t.Fatal("SKILL.md does not open with front matter")
	}
	var front struct {
		License       string `yaml:"license"`
		Name          string `yaml:"name"`
		Description   string `yaml:"description"`
		Compatibility string `yaml:"compatibility"`
	}
	if err := yaml.Unmarshal([]byte(parts[1]), &front); err != nil {
		t.Fatal(err)
	}
	if front.Name != "wellhead" {
		t.Errorf("name is %q, but the directory is wellhead", front.Name)
	}
	if n := len(front.Description); n == 0 || n > 1024 {
		t.Errorf("description has %d characters; the Agent Skills specification allows 1 to 1024", n)
	}
	if n := len(front.Compatibility); n > 500 {
		t.Errorf("compatibility has %d characters; the Agent Skills specification allows 500", n)
	}
	if !strings.Contains(parts[2], "Never run `wellhead seed` yourself") {
		t.Error("the skill no longer tells the agent to leave wellhead seed to the person")
	}

	h := newHarness()
	cli.Run(context.Background(), []string{"help"}, cli.Deps{Stdout: &h.out, Stderr: &h.err})
	usage := map[string]string{}
	command := ""
	for _, line := range strings.Split(h.out.String(), "\n") {
		if m := regexp.MustCompile(`^  wellhead ([a-z]+)`).FindStringSubmatch(line); m != nil {
			command = m[1]
		} else if !strings.HasPrefix(line, "    ") {
			command = ""
		}
		if command != "" {
			usage[command] += line + "\n"
		}
	}
	calls := regexp.MustCompile("wellhead (lint|inventory|missing|seed)([^\n`|;]*)").FindAllStringSubmatch(parts[2], -1)
	if len(calls) == 0 {
		t.Fatal("the skill names no wellhead command")
	}
	for _, call := range calls {
		for _, flag := range regexp.MustCompile(`(?:^| )(--?[a-z][a-z-]*)`).FindAllStringSubmatch(call[2], -1) {
			if !regexp.MustCompile(regexp.QuoteMeta(flag[1]) + `[ \]]`).MatchString(usage[call[1]]) {
				t.Errorf("the skill runs %q, but wellhead %s has no %s", strings.TrimSpace(call[0]), call[1], flag[1])
			}
		}
	}
}
