package cli

import (
	"strings"
	"testing"
)

func TestFindCommand(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCmd    string
		wantRest   []string
		wantFlags  []string
		wantErrStr string
	}{
		{
			name:     "plain command",
			args:     []string{"restore", "vm21", "proj"},
			wantCmd:  "restore",
			wantRest: []string{"vm21", "proj"},
		},
		{
			name:      "options before command",
			args:      []string{"--dry-run", "--verbose", "sync", "bridge", "proj"},
			wantCmd:   "sync",
			wantRest:  []string{"bridge", "proj"},
			wantFlags: []string{"--dry-run", "--verbose"},
		},
		{
			name:      "value flag before command",
			args:      []string{"--ssh-port", "2222", "backup", "vm21"},
			wantCmd:   "backup",
			wantRest:  []string{"vm21"},
			wantFlags: []string{"--ssh-port", "2222"},
		},
		{
			name:     "unknown command is returned",
			args:     []string{"nope", "vm21"},
			wantCmd:  "nope",
			wantRest: []string{"vm21"},
		},
		{
			name:      "flags only",
			args:      []string{"--dry-run"},
			wantFlags: []string{"--dry-run"},
		},
		{
			name:       "option after command",
			args:       []string{"sync", "bridge", "--dry-run"},
			wantErrStr: "options must precede the command",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, rest, flags, err := FindCommand(tt.args)
			if tt.wantErrStr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrStr) {
					t.Fatalf("err = %v, want substring %q", err, tt.wantErrStr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cmd != tt.wantCmd {
				t.Errorf("command = %q, want %q", cmd, tt.wantCmd)
			}
			if strings.Join(rest, "|") != strings.Join(tt.wantRest, "|") {
				t.Errorf("rest = %v, want %v", rest, tt.wantRest)
			}
			if strings.Join(flags, "|") != strings.Join(tt.wantFlags, "|") {
				t.Errorf("flags = %v, want %v", flags, tt.wantFlags)
			}
		})
	}
}
