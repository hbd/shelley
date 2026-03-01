package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/term"

	"github.com/hbd/shelley/config"
	"github.com/hbd/shelley/history"
	"github.com/hbd/shelley/llm"
	"github.com/hbd/shelley/tui"
)

const zshInit = `# shelley (jk) - natural language shell command generator
# Add to your .zshrc: eval "$(jk --init)"
jk() {
  local tmpfile="${TMPDIR:-/tmp}/shelley-$$"
  local errfile="$HOME/.config/shelley/last_error.json"
  JK_WRAPPER=1 command jk "$@"
  if [[ -f "$tmpfile" ]]; then
    local cmd=$(<"$tmpfile")
    command rm -f "$tmpfile"
    if [[ -n "$cmd" ]]; then
      print -s -- "$cmd"
      print -r -- "$ $cmd"
      local runfile="${TMPDIR:-/tmp}/shelley-run-$$"
      printf '%s\n' "$cmd" > "$runfile"
      . "$runfile"
      local rc=$?
      command rm -f "$runfile"
      if [[ $rc -ne 0 ]]; then
        command mkdir -p "$(dirname "$errfile")"
        printf '{"command":"%s","exit_code":%d}\n' \
          "$(print -r -- "$cmd" | sed 's/"/\\"/g')" "$rc" > "$errfile"
        print "command failed (exit $rc) — run jk --fix to retry with error context"
      else
        command rm -f "$errfile" 2>/dev/null
      fi
    fi
  fi
}`

const bashInit = `# shelley (jk) - natural language shell command generator
# Add to your .bashrc: eval "$(jk --init)"
jk() {
  local tmpfile="${TMPDIR:-/tmp}/shelley-$$"
  local errfile="$HOME/.config/shelley/last_error.json"
  JK_WRAPPER=1 command jk "$@"
  if [[ -f "$tmpfile" ]]; then
    local cmd=$(<"$tmpfile")
    command rm -f "$tmpfile"
    if [[ -n "$cmd" ]]; then
      history -s -- "$cmd"
      printf '$ %s\n' "$cmd"
      local runfile="${TMPDIR:-/tmp}/shelley-run-$$"
      printf '%s\n' "$cmd" > "$runfile"
      . "$runfile"
      local rc=$?
      command rm -f "$runfile"
      if [[ $rc -ne 0 ]]; then
        command mkdir -p "$(dirname "$errfile")"
        printf '{"command":"%s","exit_code":%d}\n' \
          "$(printf '%s' "$cmd" | sed 's/"/\\"/g')" "$rc" > "$errfile"
        printf 'command failed (exit %d) — run jk --fix to retry with error context\n' "$rc"
      else
        command rm -f "$errfile" 2>/dev/null
      fi
    fi
  fi
}`

// errorInfo matches the JSON written by the shell wrapper on command failure.
type errorInfo struct {
	Command  string `json:"command"`
	ExitCode int    `json:"exit_code"`
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--init" {
		shell := os.Getenv("SHELL")
		if strings.Contains(shell, "bash") {
			os.Stdout.WriteString(bashInit)
		} else {
			os.Stdout.WriteString(zshInit)
		}
		return
	}

	if !term.IsTerminal(int(os.Stdout.Fd())) {
		fmt.Fprintln(os.Stderr, "shelley: stdout is not a terminal — are you using the shell wrapper?")
		fmt.Fprintln(os.Stderr, "  Run: eval \"$(jk --init)\"")
		os.Exit(1)
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "shelley: %v\n", err)
		os.Exit(1)
	}

	// Check for --fix mode
	var fix *tui.FixInfo
	if len(os.Args) > 1 && os.Args[1] == "--fix" {
		fix = loadFixContext()
		if fix == nil {
			fmt.Fprintln(os.Stderr, "shelley: no previous error to fix")
			os.Exit(1)
		}
	}

	client := llm.NewClient(cfg.APIKey, cfg.BaseURL)
	model := tui.New(client, cfg.Model, fix)

	p := tea.NewProgram(model, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "shelley: %v\n", err)
		os.Exit(1)
	}

	// Pass the generated command back to the shell wrapper for execution.
	if m, ok := finalModel.(tui.Model); ok {
		if cmd := m.FinalCommand(); cmd != "" {
			if os.Getenv("JK_WRAPPER") == "1" {
				// Wrapper is active — write to temp file for it to pick up.
				tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("shelley-%d", os.Getppid()))
				if err := os.WriteFile(tmpFile, []byte(cmd), 0600); err != nil {
					fmt.Fprintf(os.Stderr, "shelley: failed to write command: %v\n", err)
				}
			} else {
				// No wrapper — print the command so the user can copy it.
				fmt.Println(cmd)
				fmt.Fprintln(os.Stderr, "hint: run eval \"$(jk --init)\" to execute commands directly")
			}
		}
	}
}

// loadFixContext reads the last error file and looks up the original prompt.
func loadFixContext() *tui.FixInfo {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}

	errPath := filepath.Join(home, ".config", "shelley", "last_error.json")
	data, err := os.ReadFile(errPath)
	if err != nil {
		return nil
	}

	var ei errorInfo
	if err := json.Unmarshal(data, &ei); err != nil || ei.Command == "" {
		return nil
	}

	// Clean up the error file
	os.Remove(errPath)

	// Look up the original prompt from history
	h := history.Load()
	prompt := h.FindByCommand(ei.Command)

	return &tui.FixInfo{
		Command:  ei.Command,
		ExitCode: ei.ExitCode,
		Prompt:   prompt,
	}
}
