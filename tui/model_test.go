package tui

import "testing"

func TestCleanCommand(t *testing.T) {
	tests := []struct {
		name, input, want string
	}{
		{"plain", "ls -la", "ls -la"},
		{"whitespace", "  ls -la  ", "ls -la"},
		{"bash fence", "```bash\nls -la\n```", "ls -la"},
		{"plain fence", "```\nls -la\n```", "ls -la"},
		{"multiline in fence", "```bash\necho a\necho b\n```", "echo a\necho b"},
		{"no closing fence", "```bash\nls -la", "ls -la"},
		{"empty", "", ""},
		{"only whitespace", "   ", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cleanCommand(tt.input); got != tt.want {
				t.Errorf("cleanCommand(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
