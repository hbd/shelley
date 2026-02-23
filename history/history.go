package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Entry is a prompt and the command it generated.
type Entry struct {
	Prompt  string `json:"prompt"`
	Command string `json:"command"`
}

// History manages a JSONL file of accepted prompt/command pairs.
type History struct {
	path    string
	entries []Entry
	pos     int    // current position in history (-1 = not browsing)
	draft   string // saved current input when browsing
}

// Load reads the history file and returns a History.
func Load() *History {
	h := &History{pos: -1}

	home, err := os.UserHomeDir()
	if err != nil {
		return h
	}
	h.path = filepath.Join(home, ".config", "shelley", "history.jsonl")

	data, err := os.ReadFile(h.path)
	if err != nil {
		return h
	}

	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var e Entry
		if json.Unmarshal([]byte(line), &e) == nil && e.Prompt != "" {
			h.entries = append(h.entries, e)
		}
	}
	return h
}

// Append adds a prompt/command pair to the history file.
func (h *History) Append(prompt, command string) {
	prompt = strings.TrimSpace(prompt)
	command = strings.TrimSpace(command)
	if prompt == "" {
		return
	}
	e := Entry{Prompt: prompt, Command: command}
	// Dedupe: skip if same prompt as last entry
	if len(h.entries) > 0 && h.entries[len(h.entries)-1].Prompt == prompt {
		return
	}
	h.entries = append(h.entries, e)

	if h.path == "" {
		return
	}
	os.MkdirAll(filepath.Dir(h.path), 0700)
	f, err := os.OpenFile(h.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	data, _ := json.Marshal(e)
	f.Write(data)
	f.WriteString("\n")
}

// Up moves back in history, returning the entry to display.
// currentInput is saved on first call so it can be restored.
func (h *History) Up(currentInput string) (Entry, bool) {
	if len(h.entries) == 0 {
		return Entry{}, false
	}
	if h.pos == -1 {
		h.draft = currentInput
		h.pos = len(h.entries) - 1
	} else if h.pos > 0 {
		h.pos--
	} else {
		return h.entries[0], false
	}
	return h.entries[h.pos], true
}

// Down moves forward in history, or restores the draft.
func (h *History) Down() (Entry, bool) {
	if h.pos == -1 {
		return Entry{}, false
	}
	if h.pos < len(h.entries)-1 {
		h.pos++
		return h.entries[h.pos], true
	}
	// Past newest entry — restore draft
	h.pos = -1
	return Entry{Prompt: h.draft}, true
}

// Reset exits history browsing mode.
func (h *History) Reset() {
	h.pos = -1
	h.draft = ""
}

// FindByCommand returns the most recent prompt that generated the given command.
func (h *History) FindByCommand(command string) string {
	for i := len(h.entries) - 1; i >= 0; i-- {
		if h.entries[i].Command == command {
			return h.entries[i].Prompt
		}
	}
	return ""
}
