package tui

import (
	"context"
	"io"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	openai "github.com/sashabaranov/go-openai"
)

// --- Messages ---

type debounceMsg struct {
	tag int
}

type streamChunkMsg struct {
	content string
	stream  *openai.ChatCompletionStream
	done    bool
}

type streamErrMsg struct {
	err error
}

type validateResultMsg struct {
	command   string
	syntaxErr string
}

// --- Commands ---

// debounceCmd returns a tick command tagged with the current counter.
func debounceCmd(tag int) tea.Cmd {
	return tea.Tick(debounceDelay, func(_ time.Time) tea.Msg {
		return debounceMsg{tag: tag}
	})
}

// streamCompletion starts a streaming request and returns the first chunk.
func streamCompletion(client *openai.Client, model, systemPrompt, userPrompt string, ctx context.Context) tea.Cmd {
	return func() tea.Msg {
		req := openai.ChatCompletionRequest{
			Model: model,
			Messages: []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleSystem, Content: systemPrompt},
				{Role: openai.ChatMessageRoleUser, Content: userPrompt},
			},
			Stream: true,
		}

		stream, err := client.CreateChatCompletionStream(ctx, req)
		if err != nil {
			return streamErrMsg{err: err}
		}

		return readNextChunk(stream)()
	}
}

// continueStream reads the next chunk from an existing stream.
func continueStream(stream *openai.ChatCompletionStream) tea.Cmd {
	return readNextChunk(stream)
}

func readNextChunk(stream *openai.ChatCompletionStream) tea.Cmd {
	return func() tea.Msg {
		resp, err := stream.Recv()
		if err == io.EOF {
			stream.Close()
			return streamChunkMsg{done: true}
		}
		if err != nil {
			stream.Close()
			return streamErrMsg{err: err}
		}

		content := ""
		if len(resp.Choices) > 0 {
			content = resp.Choices[0].Delta.Content
		}

		return streamChunkMsg{
			content: content,
			stream:  stream,
			done:    false,
		}
	}
}

// --- Explain ---

const explainSystemPrompt = `Break down a shell command into a tree of its parts. Output ONLY the tree, no other text.

Example for "find . -name '*.go' -type f -exec grep -l 'error' {} \;":
 ├─ .              search from current directory
 ├─ -name '*.go'   match filenames ending in .go
 ├─ -type f         regular files only
 └─ -exec … \;     run grep -l 'error' on each match
                      └─ -l  print only filenames with matches

Example for "ls -la /tmp":
 ├─ -l    long format (permissions, size, date)
 ├─ -a    include hidden files
 └─ /tmp  target directory

Rules:
- Use ├─ for all items except last, └─ for last
- Keep descriptions under 50 characters
- Do NOT repeat the command`

type explainResultMsg struct {
	explanation string
	err         error
}

// explainCommand asks the LLM for a tree-style breakdown of the command.
func explainCommand(client *openai.Client, model, command string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), explainTimeout)
		defer cancel()
		resp, err := client.CreateChatCompletion(
			ctx,
			openai.ChatCompletionRequest{
				Model: model,
				Messages: []openai.ChatCompletionMessage{
					{Role: openai.ChatMessageRoleSystem, Content: explainSystemPrompt},
					{Role: openai.ChatMessageRoleUser, Content: command},
				},
			},
		)
		if err != nil {
			return explainResultMsg{err: err}
		}
		if len(resp.Choices) > 0 {
			return explainResultMsg{explanation: resp.Choices[0].Message.Content}
		}
		return explainResultMsg{}
	}
}

// validateCommand runs bash -n -c to syntax-check a command without executing it.
func validateCommand(cmd string) tea.Cmd {
	return func() tea.Msg {
		out, err := exec.Command("bash", "-n", "-c", cmd).CombinedOutput()
		if err != nil {
			return validateResultMsg{
				command:   cmd,
				syntaxErr: strings.TrimSpace(string(out)),
			}
		}
		return validateResultMsg{command: cmd}
	}
}

