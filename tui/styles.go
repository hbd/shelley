package tui

import "github.com/charmbracelet/lipgloss"

var (
	// Colors
	colorGreen  = lipgloss.Color("#00FF00")
	colorYellow = lipgloss.Color("#FFFF00")
	colorRed    = lipgloss.Color("#FF5555")
	colorGray   = lipgloss.Color("#888888")
	colorCyan   = lipgloss.Color("#00FFFF")

	// Prompt input box
	promptStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#874BFD")).
			Padding(0, 1)

	// Command output box — changes border color based on state
	commandBoxBase = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			Padding(0, 1)

	commandStreamingStyle = commandBoxBase.
				BorderForeground(colorYellow)

	commandReadyStyle = commandBoxBase.
				BorderForeground(colorGreen)

	commandUnsafeStyle = commandBoxBase.
				BorderForeground(colorRed)

	// Execution output box
	outputStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorGray).
			Padding(0, 1)

	// Status bar
	statusStyle = lipgloss.NewStyle().
			Foreground(colorGray).
			MarginTop(1)

	// Warning text
	warningStyle = lipgloss.NewStyle().
			Foreground(colorRed).
			Bold(true)

	// Syntax warning text (yellow, non-blocking)
	syntaxWarningStyle = lipgloss.NewStyle().
				Foreground(colorYellow).
				Bold(true)

	// Streaming indicator
	streamingText = lipgloss.NewStyle().
			Foreground(colorYellow).
			Italic(true)

	// Confirm text
	confirmStyle = lipgloss.NewStyle().
			Foreground(colorCyan).
			Bold(true)

	// Explanation text (tab-to-explain)
	explainStyle = lipgloss.NewStyle().
			Foreground(colorGray)

	// Help box
	commandHelpStyle = commandBoxBase.
				BorderForeground(colorGray)
)
