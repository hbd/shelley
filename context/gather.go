package context

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Info holds shell context for the LLM prompt.
type Info struct {
	Cwd     string
	OS      string
	Shell   string
	History []string
	Tree    string
}

// Gather collects current shell context.
func Gather() Info {
	info := Info{
		OS:    runtime.GOOS,
		Shell: os.Getenv("SHELL"),
	}

	if cwd, err := os.Getwd(); err == nil {
		info.Cwd = cwd
	}

	info.History = recentHistory(20)
	info.Tree = dirTree()

	return info
}

func recentHistory(n int) []string {
	shell := os.Getenv("SHELL")
	var histFile string

	switch {
	case strings.Contains(shell, "zsh"):
		if home, err := os.UserHomeDir(); err == nil {
			histFile = home + "/.zsh_history"
		}
	case strings.Contains(shell, "bash"):
		if home, err := os.UserHomeDir(); err == nil {
			histFile = home + "/.bash_history"
		}
	}

	if histFile == "" {
		return nil
	}

	data, err := os.ReadFile(histFile)
	if err != nil {
		return nil
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")

	// Take last n lines, stripping zsh extended history format
	start := len(lines) - n
	if start < 0 {
		start = 0
	}

	var result []string
	for _, line := range lines[start:] {
		// zsh extended history: ": 1234567890:0;actual command"
		if idx := strings.Index(line, ";"); idx != -1 && strings.HasPrefix(line, ": ") {
			line = line[idx+1:]
		}
		line = strings.TrimSpace(line)
		if line != "" {
			result = append(result, line)
		}
	}
	return result
}

func dirTree() string {
	out, err := exec.Command("tree", "-L", "2", "--noreport", "-I", "node_modules|.git|vendor|__pycache__").Output()
	if err != nil {
		// tree not installed, fall back to ls
		out, err = exec.Command("ls", "-1").Output()
		if err != nil {
			return ""
		}
	}
	result := strings.TrimSpace(string(out))
	// Truncate if too long
	if len(result) > 2000 {
		result = result[:2000] + "\n..."
	}
	return result
}

// Format returns a formatted string of the context for inclusion in a prompt.
func (i Info) Format() string {
	var b strings.Builder

	fmt.Fprintf(&b, "OS: %s\n", i.OS)
	fmt.Fprintf(&b, "Shell: %s\n", i.Shell)
	fmt.Fprintf(&b, "CWD: %s\n", i.Cwd)

	if len(i.History) > 0 {
		b.WriteString("\nRecent commands:\n")
		for _, h := range i.History {
			fmt.Fprintf(&b, "  %s\n", h)
		}
	}

	if i.Tree != "" {
		b.WriteString("\nDirectory listing:\n")
		b.WriteString(i.Tree)
		b.WriteString("\n")
	}

	return b.String()
}
