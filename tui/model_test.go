package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func TestCleanCommand(t *testing.T) {
	tests := []struct {
		name, input, want string
	}{
		{"plain", "ls -la", "ls -la"},
		{"whitespace", "  ls -la  ", "ls -la"},
		{"bash fence", "```bash\nls -la\n```", "ls -la"},
		{"plain fence", "```\nls -la\n```", "ls -la"},
		{"multiline in fence", "```bash\necho a\necho b\n```", "echo a\necho b"},
		{"no closing fence", "```bash\nls -la", "ls -la"},
		{"empty", "", ""},
		{"only whitespace", "   ", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cleanCommand(tt.input); got != tt.want {
				t.Errorf("cleanCommand(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// --- Explain feature tests ---

func TestExplainResultMsg(t *testing.T) {
	m := Model{
		state:       stateReady,
		command:     "ls -la",
		explaining:  true,
		showExplain: true,
	}

	result, _ := m.Update(explainResultMsg{
		explanation: " ├─ -l    long format\n └─ -a    hidden files",
	})

	model := result.(Model)
	if model.explaining {
		t.Error("explaining should be false after result")
	}
	if model.explanation == "" {
		t.Error("explanation should be set")
	}
}

func TestExplainResultMsgError(t *testing.T) {
	m := Model{
		state:       stateReady,
		command:     "ls -la",
		explaining:  true,
		showExplain: true,
	}

	result, _ := m.Update(explainResultMsg{
		err: fmt.Errorf("api error"),
	})

	model := result.(Model)
	if model.explaining {
		t.Error("explaining should be false after error")
	}
	if model.explanation != "" {
		t.Error("explanation should be empty after error")
	}
}

func TestResetExplanation(t *testing.T) {
	m := Model{
		explanation: "some explanation",
		showExplain: true,
		explaining:  true,
	}
	m.resetExplanation()
	if m.explanation != "" || m.showExplain || m.explaining {
		t.Error("resetExplanation should clear all fields")
	}
}

func TestExplainSystemPrompt(t *testing.T) {
	if !strings.Contains(explainSystemPrompt, "├─") {
		t.Error("prompt should contain tree characters")
	}
	if !strings.Contains(explainSystemPrompt, "└─") {
		t.Error("prompt should contain tree end characters")
	}
	if !strings.Contains(explainSystemPrompt, "Do NOT repeat the command") {
		t.Error("prompt should instruct not to repeat the command")
	}
}

func TestTabExplainFirstPress(t *testing.T) {
	m := Model{
		state:   stateReady,
		command: "ls -la",
	}

	result, cmd := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	model := result.(Model)

	if !model.showExplain {
		t.Error("showExplain should be true after Tab")
	}
	if !model.explaining {
		t.Error("explaining should be true (request in flight)")
	}
	if cmd == nil {
		t.Error("should return a command for the explain request")
	}
}

func TestTabExplainToggleOff(t *testing.T) {
	m := Model{
		state:       stateReady,
		command:     "ls -la",
		showExplain: true,
		explanation: "cached explanation",
	}

	result, cmd := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	model := result.(Model)

	if model.showExplain {
		t.Error("showExplain should be false after toggle off")
	}
	if cmd != nil {
		t.Error("should not fire a new request when toggling off")
	}
}

func TestTabExplainToggleOnCached(t *testing.T) {
	m := Model{
		state:       stateReady,
		command:     "ls -la",
		showExplain: false,
		explanation: "cached explanation",
	}

	result, cmd := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	model := result.(Model)

	if !model.showExplain {
		t.Error("showExplain should be true")
	}
	if model.explaining {
		t.Error("should not be explaining when cached")
	}
	if cmd != nil {
		t.Error("should not fire a new request when explanation is cached")
	}
}

// --- Slash command tests ---

func TestSlashHelp(t *testing.T) {
	ti := textinput.New()
	ti.SetValue("/help")

	m := Model{
		state: stateIdle,
		input: ti,
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model := result.(Model)

	if model.state != stateHelp {
		t.Errorf("expected stateHelp, got %d", model.state)
	}
	if model.input.Value() != "" {
		t.Error("input should be cleared after /help")
	}
}

func TestSlashUnknown(t *testing.T) {
	ti := textinput.New()
	ti.SetValue("/unknown")

	m := Model{
		state: stateIdle,
		input: ti,
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model := result.(Model)

	if model.err == nil {
		t.Error("should set error for unknown slash command")
	}
}

func TestHelpDismiss(t *testing.T) {
	m := Model{
		state: stateHelp,
		input: textinput.New(),
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	model := result.(Model)

	if model.state != stateIdle {
		t.Errorf("expected stateIdle after dismissing help, got %d", model.state)
	}
}

func TestDebounceSkipsSlashCommand(t *testing.T) {
	ti := textinput.New()
	ti.SetValue("/help")

	m := Model{
		state:       stateIdle,
		debounceTag: 1,
		input:       ti,
	}

	result, cmd := m.Update(debounceMsg{tag: 1})
	model := result.(Model)

	if model.state != stateIdle {
		t.Errorf("expected stateIdle, got %d", model.state)
	}
	if cmd != nil {
		t.Error("should not fire streaming for slash command")
	}
}

func TestHelpTextContent(t *testing.T) {
	if !strings.Contains(helpText, "Tab") {
		t.Error("help should mention Tab key")
	}
	if !strings.Contains(helpText, "/help") {
		t.Error("help should mention /help command")
	}
	if !strings.Contains(helpText, "--fix") {
		t.Error("help should mention --fix")
	}
}

// --- Timeout and error handling tests ---

func TestStreamErrTimeout(t *testing.T) {
	m := Model{
		state:   stateStreaming,
		command: "",
	}

	result, _ := m.Update(streamErrMsg{err: context.DeadlineExceeded})
	model := result.(Model)

	if model.state != stateIdle {
		t.Errorf("expected stateIdle, got %d", model.state)
	}
	if model.err == nil || !strings.Contains(model.err.Error(), "timed out") {
		t.Errorf("expected timeout error, got %v", model.err)
	}
}

func TestStreamErrGeneric(t *testing.T) {
	m := Model{
		state:   stateStreaming,
		command: "",
	}

	result, _ := m.Update(streamErrMsg{err: fmt.Errorf("connection refused")})
	model := result.(Model)

	if model.state != stateIdle {
		t.Errorf("expected stateIdle, got %d", model.state)
	}
	if model.err == nil || !strings.Contains(model.err.Error(), "connection refused") {
		t.Errorf("expected original error, got %v", model.err)
	}
}

func TestEmptyCommandAfterStream(t *testing.T) {
	m := Model{
		state:   stateStreaming,
		command: "   ",
	}

	result, cmd := m.Update(streamChunkMsg{done: true})
	model := result.(Model)

	if model.state != stateIdle {
		t.Errorf("expected stateIdle for empty command, got %d", model.state)
	}
	if model.err == nil || !strings.Contains(model.err.Error(), "no command generated") {
		t.Errorf("expected 'no command generated' error, got %v", model.err)
	}
	if cmd != nil {
		t.Error("should not fire validation for empty command")
	}
}

func TestNonEmptyCommandAfterStream(t *testing.T) {
	m := Model{
		state:   stateStreaming,
		command: "ls -la",
	}

	result, cmd := m.Update(streamChunkMsg{done: true})
	model := result.(Model)

	if model.state != stateValidating {
		t.Errorf("expected stateValidating, got %d", model.state)
	}
	if cmd == nil {
		t.Error("should fire validation command")
	}
}
