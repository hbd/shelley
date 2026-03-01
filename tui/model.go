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

const (
	debounceDelay  = 500 * time.Millisecond
	streamTimeout  = 5 * time.Second
	explainTimeout = 5 * time.Second
)

// state represents the current TUI state.
type state int

const (
	stateIdle       state = iota
	stateStreaming         // LLM is streaming a command
	stateValidating        // running syntax check on completed command
	stateReady             // command is ready to execute
	stateConfirming        // command flagged as unsafe, awaiting y/n
	stateHelp              // showing help screen
)

// FixInfo carries context from a previously failed command for --fix mode.
type FixInfo struct {
	Command  string
	ExitCode int
	Prompt   string // original prompt that generated the failed command
}

const helpText = `jk — natural language shell commands

Keys
  Enter       Execute the generated command
  Tab         Explain command (tree breakdown of flags and args)
  Esc         Cancel current command, return to editing
  Up/Down     Browse prompt history
  Ctrl+C      Quit

Commands
  /help       Show this help

When a command fails, run jk --fix to retry with error context.`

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

	// Explain (tab-to-explain)
	explanation string // cached LLM explanation for current command
	explaining  bool   // true while explain request is in flight
	showExplain bool   // true when explanation is visible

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
		if context.DeadlineExceeded == msg.err || strings.Contains(msg.err.Error(), "deadline exceeded") {
			m.err = fmt.Errorf("request timed out — try again")
		} else {
			m.err = msg.err
		}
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

	case explainResultMsg:
		m.explaining = false
		if msg.err == nil && msg.explanation != "" {
			m.explanation = strings.TrimSpace(msg.explanation)
		}
		return m, nil

	case startFixMsg:
		m.state = stateStreaming
		m.command = ""
		m.err = nil
		ctx, cancel := context.WithTimeout(context.Background(), streamTimeout)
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
				m.resetExplanation()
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
				m.resetExplanation()
				if m.command != "" {
					m.state = stateReady
				} else {
					m.state = stateIdle
				}
			}
			return m, nil
		}

		// Slash commands (idle only)
		if isEnter(msg) && m.state == stateIdle && strings.HasPrefix(strings.TrimSpace(m.input.Value()), "/") {
			return m.handleSlashCommand(strings.TrimSpace(m.input.Value()))
		}

		if isEnter(msg) && m.state == stateIdle && m.command == "" && m.input.Value() != "" {
			// If user presses enter with no command yet, trigger immediately
			m.cancelStream()
			m.debounceTag++
			m.state = stateStreaming
			m.command = ""
			m.err = nil
			m.resetExplanation()
			m.history.Reset()

			ctx, cancel := context.WithTimeout(context.Background(), streamTimeout)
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
		m.resetExplanation()
		m.debounceTag++

		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)

		if m.input.Value() == "" {
			return m, cmd
		}

		return m, tea.Batch(cmd, debounceCmd(m.debounceTag))

	case stateHelp:
		// Any key dismisses help
		m.state = stateIdle
		return m, nil

	case stateReady:
		if isEnter(msg) {
			// Store command and exit TUI — main.go will execute it
			m.finalPrompt = m.input.Value()
			m.finalCmd = m.command
			m.history.Append(m.finalPrompt, m.finalCmd)
			return m, tea.Quit
		}
		if isTab(msg) {
			if m.showExplain {
				m.showExplain = false
				return m, nil
			}
			m.showExplain = true
			if m.explanation != "" {
				return m, nil
			}
			m.explaining = true
			return m, explainCommand(m.client, m.model, m.command)
		}
		if isUp(msg) {
			if entry, ok := m.history.Up(m.input.Value()); ok {
				m.input.SetValue(entry.Prompt)
				m.input.CursorEnd()
				m.command = entry.Command
				m.resetExplanation()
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
				m.resetExplanation()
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
			m.resetExplanation()
			m.history.Reset()
			return m, nil
		}
		// Any other key: start editing again
		m.history.Reset()
		m.state = stateIdle
		m.command = ""
		m.syntaxWarning = ""
		m.resetExplanation()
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
		if isTab(msg) {
			if m.showExplain {
				m.showExplain = false
				return m, nil
			}
			m.showExplain = true
			if m.explanation != "" {
				return m, nil
			}
			m.explaining = true
			return m, explainCommand(m.client, m.model, m.command)
		}
		// Any other key cancels
		m.state = stateIdle
		m.command = ""
		m.warning = ""
		m.resetExplanation()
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

	// Don't stream slash commands
	if strings.HasPrefix(strings.TrimSpace(prompt), "/") {
		return m, nil
	}

	m.state = stateStreaming
	m.command = ""
	m.err = nil

	ctx, cancel := context.WithTimeout(context.Background(), streamTimeout)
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
		if m.command == "" {
			m.state = stateIdle
			m.err = fmt.Errorf("no command generated — try rephrasing")
			return m, nil
		}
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

func (m *Model) resetExplanation() {
	m.explanation = ""
	m.showExplain = false
	m.explaining = false
}

func (m Model) handleSlashCommand(input string) (tea.Model, tea.Cmd) {
	switch input {
	case "/help":
		m.state = stateHelp
		m.input.SetValue("")
		return m, nil
	default:
		m.err = fmt.Errorf("unknown command: %s (try /help)", input)
		m.input.SetValue("")
		return m, nil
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
		case stateHelp:
			cmdStyle = commandHelpStyle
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
		var parts []string
		parts = append(parts, m.command)
		if m.syntaxWarning != "" {
			parts = append(parts, syntaxWarningStyle.Render("syntax warning: "+m.syntaxWarning))
		}
		if m.showExplain {
			if m.explaining {
				parts = append(parts, explainStyle.Render("  explaining..."))
			} else if m.explanation != "" {
				parts = append(parts, explainStyle.Render(m.explanation))
			}
		}
		return strings.Join(parts, "\n")
	case stateConfirming:
		var parts []string
		parts = append(parts, m.command)
		if m.showExplain {
			if m.explaining {
				parts = append(parts, explainStyle.Render("  explaining..."))
			} else if m.explanation != "" {
				parts = append(parts, explainStyle.Render(m.explanation))
			}
		}
		parts = append(parts, warningStyle.Render(m.warning))
		parts = append(parts, confirmStyle.Render("execute anyway? (y/N)"))
		return strings.Join(parts, "\n")
	case stateHelp:
		return helpText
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
		return "enter to execute | tab to explain | esc to cancel | ctrl+c to quit"
	case stateConfirming:
		return "y to confirm | tab to explain | any key to cancel | ctrl+c to quit"
	case stateHelp:
		return "press any key to continue | ctrl+c to quit"
	default:
		return "type a prompt | /help for commands | ctrl+c to quit"
	}
}
