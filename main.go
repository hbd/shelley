package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hbd/shelley/config"
	"github.com/hbd/shelley/llm"
	"github.com/hbd/shelley/tui"
)

func main() {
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

	// If the user confirmed a command, execute it in the real shell
	if m, ok := finalModel.(tui.Model); ok {
		if cmd := m.FinalCommand(); cmd != "" {
			runCommand(cmd)
		}
	}
}

func appendToHistory(command string) {
	shell := os.Getenv("SHELL")
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}

	// Use HISTFILE if set, otherwise infer from shell
	histFile := os.Getenv("HISTFILE")
	if histFile == "" {
		switch {
		case strings.Contains(shell, "zsh"):
			histFile = filepath.Join(home, ".zsh_history")
		case strings.Contains(shell, "bash"):
			histFile = filepath.Join(home, ".bash_history")
		default:
			return
		}
	}

	f, err := os.OpenFile(histFile, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()

	if strings.Contains(shell, "zsh") {
		// zsh extended history format: ": <timestamp>:0;<command>"
		fmt.Fprintf(f, ": %d:0;%s\n", time.Now().Unix(), command)
	} else {
		fmt.Fprintf(f, "%s\n", command)
	}
}

func runCommand(command string) {
	shell := "/bin/sh"
	if runtime.GOOS == "darwin" {
		if zsh, err := exec.LookPath("zsh"); err == nil {
			shell = zsh
		}
	}

	cmd := exec.Command(shell, "-c", command)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	appendToHistory(command)
	fmt.Printf("$ %s\n", command)

	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "shelley: %v\n", err)
		os.Exit(1)
	}
}
