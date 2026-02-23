package tui

import "testing"

func TestValidateCommand(t *testing.T) {
	tests := []struct {
		name    string
		cmd     string
		wantErr bool
	}{
		{"valid echo", "echo hello", false},
		{"valid pipe", "ls | grep foo", false},
		{"valid find exec", `find . -exec echo {} \;`, false},
		{"valid chained", "echo a && echo b", false},
		{"unterminated string", "echo 'unterminated", true},
		{"bad paren", "echo )", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := validateCommand(tt.cmd)
			msg := cmd()
			result, ok := msg.(validateResultMsg)
			if !ok {
				t.Fatal("unexpected message type")
			}
			hasErr := result.syntaxErr != ""
			if hasErr != tt.wantErr {
				t.Errorf("syntaxErr=%q, wantErr=%v", result.syntaxErr, tt.wantErr)
			}
		})
	}
}
