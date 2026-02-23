package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/term"

	"github.com/hbd/shelley/config"
	"github.com/hbd/shelley/llm"
	"github.com/hbd/shelley/tui"
)

const zshInit = `# shelley (jk) - natural language shell command generator
# Add to your .zshrc: eval "$(jk --init)"
jk() {
  local tmpfile="${TMPDIR:-/tmp}/shelley-$$"
  command jk "$@"
  if [[ -f "$tmpfile" ]]; then
    local cmd=$(<"$tmpfile")
    command rm -f "$tmpfile"
    [[ -n "$cmd" ]] && print -z -- "$cmd"
  fi
}`

const bashInit = `# shelley (jk) - natural language shell command generator
# Add to your .bashrc: eval "$(jk --init)"
jk() {
  local tmpfile="${TMPDIR:-/tmp}/shelley-$$"
  command jk "$@"
  if [[ -f "$tmpfile" ]]; then
    local cmd=$(<"$tmpfile")
    command rm -f "$tmpfile"
    if [[ -n "$cmd" ]]; then
      read -e -i "$cmd" -p "$ " cmd
      eval "$cmd"
    fi
  fi
}`

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--init" {
		shell := os.Getenv("SHELL")
		if strings.Contains(shell, "bash") {
			fmt.Print(bashInit)
		} else {
			fmt.Print(zshInit)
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

	client := llm.NewClient(cfg.APIKey, cfg.BaseURL)
	model := tui.New(client, cfg.Model)

	p := tea.NewProgram(model, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "shelley: %v\n", err)
		os.Exit(1)
	}

	// Write the command to a temp file keyed by parent shell PID.
	// The shell wrapper function reads it and loads it via print -z.
	if m, ok := finalModel.(tui.Model); ok {
		if cmd := m.FinalCommand(); cmd != "" {
			tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("shelley-%d", os.Getppid()))
			os.WriteFile(tmpFile, []byte(cmd), 0600)
		}
	}
}
