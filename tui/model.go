package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	openai "github.com/sashabaranov/go-openai"

	ctxpkg "github.com/hbd/shelley/context"
	"github.com/hbd/shelley/history"
	"github.com/hbd/shelley/llm"
	"github.com/hbd/shelley/safety"
)

// Ensure Model satisfies tea.Model interface.
var _ tea.Model = Model{}

const debounceDelay = 500 * time.Millisecond

// state represents the current TUI state.
type state int

const (
	stateIdle       state = iota
	stateStreaming         // LLM is streaming a command
	stateValidating        // running syntax check on completed command
	stateReady             // command is ready to execute
	stateConfirming        // command flagged as unsafe, awaiting y/n
)

// FixInfo carries context from a previously failed command for --fix mode.
type FixInfo struct {
	Command  string
	ExitCode int
	Prompt   string // original prompt that generated the failed command
}

// startFixMsg triggers auto-streaming in --fix mode.
type startFixMsg struct{}

// Model is the bubbletea model for the TUI.
type Model struct {
	// Dependencies
	client *openai.Client
	model  string

	// UI components
	input textinput.Model
	width int

	// State
	state         state
	debounceTag   int
	command       string
	warning       string
	syntaxWarning string // yellow warning from bash -n validation
	err           error
	systemPrompt  string
	finalCmd      string // command to execute after TUI exits
	finalPrompt   string // prompt that generated the final command
	fixMode       bool   // true when launched via --fix

	// History
	history *history.History

	// Stream cancellation
	streamCancel context.CancelFunc
}

// FinalCommand returns the command to execute after the TUI exits, if any.
func (m Model) FinalCommand() string {
	return m.finalCmd
}

// FinalPrompt returns the prompt that generated the final command.
func (m Model) FinalPrompt() string {
	return m.finalPrompt
}

// New creates a new TUI model. Pass a non-nil FixInfo to enter --fix mode.
func New(client *openai.Client, model string, fix *FixInfo) Model {
	ti := textinput.New()
	ti.Placeholder = "describe what you want to do..."
	ti.Focus()
	ti.CharLimit = 500
	ti.Prompt = "> "

	// Gather context and build system prompt
	info := ctxpkg.Gather()
	var sysPrompt string
	var fixMode bool

	if fix != nil {
		sysPrompt = llm.BuildFixPrompt(info, fix.Command, fix.ExitCode)
		if fix.Prompt != "" {
			ti.SetValue(fix.Prompt)
		}
		fixMode = true
	} else {
		sysPrompt = llm.BuildSystemPrompt(info)
	}

	return Model{
		client:       client,
		model:        model,
		input:        ti,
		state:        stateIdle,
		systemPrompt: sysPrompt,
		history:      history.Load(),
		fixMode:      fixMode,
	}
}

func (m Model) Init() tea.Cmd {
	if m.fixMode {
		return tea.Batch(textinput.Blink, func() tea.Msg { return startFixMsg{} })
	}
	return textinput.Blink
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.input.Width = msg.Width - 6 // account for border + padding
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case debounceMsg:
		return m.handleDebounce(msg)

	case streamChunkMsg:
		return m.handleStreamChunk(msg)

	case streamErrMsg:
		m.err = msg.err
		m.state = stateIdle
		return m, nil

	case validateResultMsg:
		if m.state != stateValidating {
			return m, nil
		}
		if msg.syntaxErr != "" {
			m.syntaxWarning = msg.syntaxErr
		}
		if warning := safety.Check(m.command); warning != "" {
			m.warning = warning
			m.state = stateConfirming
		} else {
			m.state = stateReady
		}
		return m, nil

	case startFixMsg:
		m.state = stateStreaming
		m.command = ""
		m.err = nil
		ctx, cancel := context.WithCancel(context.Background())
		m.streamCancel = cancel
		return m, streamCompletion(m.client, m.model, m.systemPrompt, m.input.Value(), ctx)

	}

	// Pass through to textinput
	if m.state == stateIdle || m.state == stateStreaming {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if isCtrlC(msg) {
		return m, tea.Quit
	}

	switch m.state {
	case stateValidating:
		// Validation is near-instant, ignore keys
		return m, nil

	case stateIdle, stateStreaming:
		// Arrow-up/down: browse prompt history
		if m.state == stateIdle && isUp(msg) {
			if entry, ok := m.history.Up(m.input.Value()); ok {
				m.input.SetValue(entry.Prompt)
				m.input.CursorEnd()
				m.command = entry.Command
				if m.command != "" {
					m.state = stateReady
				}
			}
			return m, nil
		}
		if m.state == stateIdle && isDown(msg) {
			if entry, ok := m.history.Down(); ok {
				m.input.SetValue(entry.Prompt)
				m.input.CursorEnd()
				m.command = entry.Command
				if m.command != "" {
					m.state = stateReady
				} else {
					m.state = stateIdle
				}
			}
			return m, nil
		}

		if isEnter(msg) && m.state == stateIdle && m.command == "" && m.input.Value() != "" {
			// If user presses enter with no command yet, trigger immediately
			m.cancelStream()
			m.debounceTag++
			m.state = stateStreaming
			m.command = ""
			m.err = nil
			m.history.Reset()

			ctx, cancel := context.WithCancel(context.Background())
			m.streamCancel = cancel

			return m, streamCompletion(m.client, m.model, m.systemPrompt, m.input.Value(), ctx)
		}

		if isEnter(msg) {
			// Do nothing if there's no command ready
			return m, nil
		}

		// Any keystroke cancels current stream and restarts debounce
		m.history.Reset()
		m.cancelStream()
		m.state = stateIdle
		m.command = ""
		m.err = nil
		m.debounceTag++

		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)

		if m.input.Value() == "" {
			return m, cmd
		}

		return m, tea.Batch(cmd, debounceCmd(m.debounceTag))

	case stateReady:
		if isEnter(msg) {
			// Store command and exit TUI — main.go will execute it
			m.finalPrompt = m.input.Value()
			m.finalCmd = m.command
			m.history.Append(m.finalPrompt, m.finalCmd)
			return m, tea.Quit
		}
		if isUp(msg) {
			if entry, ok := m.history.Up(m.input.Value()); ok {
				m.input.SetValue(entry.Prompt)
				m.input.CursorEnd()
				m.command = entry.Command
				if m.command == "" {
					m.state = stateIdle
				}
			}
			return m, nil
		}
		if isDown(msg) {
			if entry, ok := m.history.Down(); ok {
				m.input.SetValue(entry.Prompt)
				m.input.CursorEnd()
				m.command = entry.Command
				if m.command == "" {
					m.state = stateIdle
				}
			}
			return m, nil
		}
		if isEsc(msg) {
			// Cancel, go back to idle
			m.state = stateIdle
			m.command = ""
			m.history.Reset()
			return m, nil
		}
		// Any other key: start editing again
		m.history.Reset()
		m.state = stateIdle
		m.command = ""
		m.syntaxWarning = ""
		m.debounceTag++

		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, tea.Batch(cmd, debounceCmd(m.debounceTag))

	case stateConfirming:
		if isRune(msg, 'y') || isRune(msg, 'Y') {
			m.finalPrompt = m.input.Value()
			m.finalCmd = m.command
			m.history.Append(m.finalPrompt, m.finalCmd)
			return m, tea.Quit
		}
		// Any other key cancels
		m.state = stateIdle
		m.command = ""
		m.warning = ""
		return m, nil

	}

	return m, nil
}

func (m Model) handleDebounce(msg debounceMsg) (tea.Model, tea.Cmd) {
	// Only proceed if this debounce tag matches (no keystrokes since)
	if msg.tag != m.debounceTag {
		return m, nil
	}

	prompt := m.input.Value()
	if prompt == "" {
		return m, nil
	}

	m.state = stateStreaming
	m.command = ""
	m.err = nil

	ctx, cancel := context.WithCancel(context.Background())
	m.streamCancel = cancel

	return m, streamCompletion(m.client, m.model, m.systemPrompt, prompt, ctx)
}

func (m Model) handleStreamChunk(msg streamChunkMsg) (tea.Model, tea.Cmd) {
	if m.state != stateStreaming {
		// Stream was cancelled, ignore late chunks
		return m, nil
	}

	if msg.done {
		// Stream complete — clean up and validate syntax before proceeding
		m.command = cleanCommand(m.command)
		m.syntaxWarning = ""
		m.state = stateValidating
		return m, validateCommand(m.command)
	}

	m.command += msg.content

	return m, continueStream(msg.stream)
}

func (m *Model) cancelStream() {
	if m.streamCancel != nil {
		m.streamCancel()
		m.streamCancel = nil
	}
}

// cleanCommand strips markdown code fences and whitespace from LLM output.
func cleanCommand(s string) string {
	s = strings.TrimSpace(s)
	// Strip ```bash or ``` fences
	if strings.HasPrefix(s, "```") {
		lines := strings.Split(s, "\n")
		if len(lines) >= 2 {
			lines = lines[1:] // remove opening fence
		}
		if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "```" {
			lines = lines[:len(lines)-1] // remove closing fence
		}
		s = strings.Join(lines, "\n")
	}
	return strings.TrimSpace(s)
}

func (m Model) View() string {
	w := m.width
	if w == 0 {
		w = 80
	}
	boxWidth := w - 2

	var sections []string

	// 1. Prompt input
	inputBox := promptStyle.Width(boxWidth).Render(m.input.View())
	sections = append(sections, inputBox)

	// 2. Command box
	commandContent := m.commandView()
	if commandContent != "" {
		var cmdStyle lipgloss.Style
		switch m.state {
		case stateStreaming, stateValidating:
			cmdStyle = commandStreamingStyle
		case stateConfirming:
			cmdStyle = commandUnsafeStyle
		default:
			cmdStyle = commandReadyStyle
		}
		cmdBox := cmdStyle.Width(boxWidth).Render(commandContent)
		sections = append(sections, cmdBox)
	}

	// 3. Status bar
	sections = append(sections, statusStyle.Render(m.statusText()))

	return lipgloss.JoinVertical(lipgloss.Left, sections...)
}

func (m Model) commandView() string {
	switch m.state {
	case stateStreaming:
		if m.command == "" {
			return streamingText.Render("thinking...")
		}
		return m.command + streamingText.Render("...")
	case stateValidating:
		return m.command + streamingText.Render(" validating...")
	case stateReady:
		if m.syntaxWarning != "" {
			return m.command + "\n" +
				syntaxWarningStyle.Render("syntax warning: "+m.syntaxWarning)
		}
		return m.command
	case stateConfirming:
		return m.command + "\n" +
			warningStyle.Render(m.warning) + "\n" +
			confirmStyle.Render("execute anyway? (y/N)")
	default:
		if m.err != nil {
			return warningStyle.Render(fmt.Sprintf("error: %v", m.err))
		}
		return ""
	}
}

func (m Model) statusText() string {
	switch m.state {
	case stateStreaming:
		return "streaming... | ctrl+c to quit"
	case stateValidating:
		return "validating... | ctrl+c to quit"
	case stateReady:
		return "enter to execute | esc to cancel | ctrl+c to quit"
	case stateConfirming:
		return "y to confirm | any key to cancel | ctrl+c to quit"
	default:
		return "type a prompt | ctrl+c to quit"
	}
}
