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

func isUp(msg tea.KeyMsg) bool {
	return msg.Type == tea.KeyUp
}

func isDown(msg tea.KeyMsg) bool {
	return msg.Type == tea.KeyDown
}

func isTab(msg tea.KeyMsg) bool {
	return msg.Type == tea.KeyTab
}

func isRune(msg tea.KeyMsg, r rune) bool {
	return msg.Type == tea.KeyRunes && len(msg.Runes) == 1 && msg.Runes[0] == r
}
