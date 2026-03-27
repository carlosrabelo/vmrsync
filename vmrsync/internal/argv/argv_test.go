package argv

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitArgs(t *testing.T) {
	tests := []struct {
		name      string
		input     []string
		wantPos   []string
		wantFlags []string
		wantErr   string
	}{
		{
			name:    "positional only",
			input:   []string{"sync", "vm21", "project1"},
			wantPos: []string{"sync", "vm21", "project1"},
		},
		{
			name:      "flags before positional",
			input:     []string{"--dry-run", "sync", "vm21"},
			wantPos:   []string{"sync", "vm21"},
			wantFlags: []string{"--dry-run"},
		},
		{
			name:      "value flag then more flags then positional",
			input:     []string{"--exclude-from", "patterns.txt", "--dry-run", "backup", "vm21", "proj"},
			wantPos:   []string{"backup", "vm21", "proj"},
			wantFlags: []string{"--exclude-from", "patterns.txt", "--dry-run"},
		},
		{
			name:      "timeout-seconds equals form",
			input:     []string{"--timeout-seconds=0", "backup", "vm21"},
			wantPos:   []string{"backup", "vm21"},
			wantFlags: []string{"--timeout-seconds=0"},
		},
		{
			name:      "ssh-key equals form",
			input:     []string{"--ssh-key=/tmp/id_rsa", "restore", "vm21"},
			wantPos:   []string{"restore", "vm21"},
			wantFlags: []string{"--ssh-key=/tmp/id_rsa"},
		},
		{
			name:      "flags only",
			input:     []string{"--dry-run"},
			wantFlags: []string{"--dry-run"},
		},
		{
			name:  "empty input",
			input: []string{},
		},
		{
			name:    "option after command",
			input:   []string{"sync", "vm21", "--dry-run"},
			wantErr: "options must precede the command",
		},
		{
			name:    "option after folder",
			input:   []string{"backup", "vm21", "proj", "--staging"},
			wantErr: "unexpected option \"--staging\" after \"proj\"",
		},
		{
			name:    "option between positionals",
			input:   []string{"sync", "vm21", "--dry-run", "proj"},
			wantErr: "unexpected option \"--dry-run\" after \"vm21\"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pos, flags, err := SplitArgs(tt.input)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tt.wantErr)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %q, want substring %q", err.Error(), tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(pos, tt.wantPos) {
				t.Errorf("positional = %v, want %v", pos, tt.wantPos)
			}
			if !reflect.DeepEqual(flags, tt.wantFlags) {
				t.Errorf("flags = %v, want %v", flags, tt.wantFlags)
			}
		})
	}
}
