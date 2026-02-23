package llm

import (
	"strings"
	"testing"

	ctx "github.com/hbd/shelley/context"
)

func TestBuildSystemPrompt_EscapingRules(t *testing.T) {
	info := ctx.Info{OS: "darwin", Shell: "/bin/zsh", Cwd: "/tmp"}
	prompt := BuildSystemPrompt(info)

	rules := []string{
		"escape shell metacharacters",
		`\;`,
		"Quote arguments",
		"single quotes",
	}
	for _, r := range rules {
		if !strings.Contains(prompt, r) {
			t.Errorf("prompt missing rule containing %q", r)
		}
	}
}

func TestBuildFixPrompt(t *testing.T) {
	info := ctx.Info{OS: "darwin", Shell: "/bin/zsh", Cwd: "/tmp"}
	prompt := BuildFixPrompt(info, "bad-cmd --flag", 127)

	if !strings.Contains(prompt, "bad-cmd --flag") {
		t.Error("fix prompt missing failed command")
	}
	if !strings.Contains(prompt, "127") {
		t.Error("fix prompt missing exit code")
	}
	if !strings.Contains(prompt, "failed") {
		t.Error("fix prompt missing failure context")
	}
	// Should also contain base prompt rules
	if !strings.Contains(prompt, "escape shell metacharacters") {
		t.Error("fix prompt missing base escaping rules")
	}
}
