package llm

import (
	"fmt"
	"strings"

	ctx "github.com/hbd/shelley/context"
)

// BuildSystemPrompt constructs the system prompt from shell context.
func BuildSystemPrompt(info ctx.Info) string {
	var b strings.Builder

	b.WriteString(`You are a shell command generator. Given a natural language description, output ONLY the shell command. No explanation, no markdown, no code fences — just the raw command.

Rules:
- Output exactly one command (use pipes, &&, or ; to chain if needed)
- Use the provided context (OS, shell, cwd, recent history) to tailor the command
- Prefer common, portable commands
- If the request is ambiguous, pick the most likely interpretation
- Never output anything besides the command itself
- Always escape shell metacharacters for the target shell
- For find -exec, always terminate with escaped semicolon: \;  (not bare ;)
- Quote arguments containing spaces, globs, or special characters
- Prefer single quotes for literal strings, double quotes when variable expansion is needed

`)

	fmt.Fprintf(&b, "Context:\n%s", info.Format())

	return b.String()
}

// BuildFixPrompt constructs the system prompt for --fix mode, adding error context.
func BuildFixPrompt(info ctx.Info, failedCmd string, exitCode int) string {
	var b strings.Builder

	b.WriteString(BuildSystemPrompt(info))

	fmt.Fprintf(&b, "\nThe previous command failed. Fix it.\n")
	fmt.Fprintf(&b, "Failed command: %s\n", failedCmd)
	fmt.Fprintf(&b, "Exit code: %d\n", exitCode)

	return b.String()
}
