package tui

import "github.com/charmbracelet/bubbletea"

func isEnter(msg tea.KeyMsg) bool {
	return msg.Type == tea.KeyEnter
}

func isCtrlC(msg tea.KeyMsg) bool {
	return msg.Type == tea.KeyCtrlC
}

func isEsc(msg tea.KeyMsg) bool {
	return msg.Type == tea.KeyEsc
}

func isRune(msg tea.KeyMsg, r rune) bool {
	return msg.Type == tea.KeyRunes && len(msg.Runes) == 1 && msg.Runes[0] == r
}
