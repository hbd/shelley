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

`)

	fmt.Fprintf(&b, "Context:\n%s", info.Format())

	return b.String()
}
