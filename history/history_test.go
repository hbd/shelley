package history

import "testing"

func TestFindByCommand(t *testing.T) {
	h := &History{
		entries: []Entry{
			{Prompt: "list files", Command: "ls -la"},
			{Prompt: "find big files", Command: "find . -size +100M"},
			{Prompt: "list again", Command: "ls -la"},
		},
	}

	// Most recent match wins
	if got := h.FindByCommand("ls -la"); got != "list again" {
		t.Errorf("got %q, want %q", got, "list again")
	}

	// Unique match
	if got := h.FindByCommand("find . -size +100M"); got != "find big files" {
		t.Errorf("got %q, want %q", got, "find big files")
	}

	// No match returns empty
	if got := h.FindByCommand("nonexistent"); got != "" {
		t.Errorf("got %q, want empty", got)
	}

	// Empty history
	empty := &History{}
	if got := empty.FindByCommand("anything"); got != "" {
		t.Errorf("empty history: got %q, want empty", got)
	}
}
