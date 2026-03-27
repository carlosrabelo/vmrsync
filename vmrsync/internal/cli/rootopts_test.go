package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/config"
)

func setupRootsHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	for _, name := range []string{"Sources", "Sources1", "Sources2"} {
		if err := os.MkdirAll(filepath.Join(home, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestSplitRootOptions(t *testing.T) {
	home := setupRootsHome(t)

	tests := []struct {
		name      string
		flags     []string
		wantLocal string
		wantRest  []string
		wantErr   string
	}{
		{
			name:      "numeric root 1",
			flags:     []string{"--root", "1", "--dry-run"},
			wantLocal: filepath.Join(home, "Sources1"),
			wantRest:  []string{"--dry-run"},
		},
		{
			name:      "root value with source name",
			flags:     []string{"--root", "Sources2", "--exclude", "*.log"},
			wantLocal: filepath.Join(home, "Sources2"),
			wantRest:  []string{"--exclude", "*.log"},
		},
		{
			name:      "root equals form",
			flags:     []string{"--root=2"},
			wantLocal: filepath.Join(home, "Sources2"),
		},
		{
			name:      "short -r value zero",
			flags:     []string{"-r", "0", "--verbose"},
			wantLocal: filepath.Join(home, "Sources"),
			wantRest:  []string{"--verbose"},
		},
		{
			name:     "unknown shorthand flag untouched",
			flags:    []string{"--s1"},
			wantRest: []string{"--s1"},
		},
		{
			name:     "unknown flag untouched",
			flags:    []string{"--bogus"},
			wantRest: []string{"--bogus"},
		},
		{
			name:    "two selectors",
			flags:   []string{"--root", "1", "--root", "2"},
			wantErr: "only one root selector",
		},
		{
			name:    "root missing value",
			flags:   []string{"--root", "--dry-run"},
			wantErr: "--root requires a value",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sel, rest, err := SplitRootOptions(tt.flags)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantLocal != "" {
				if sel == nil || sel.Local != tt.wantLocal {
					t.Errorf("selection = %+v, want local %q", sel, tt.wantLocal)
				}
			} else if sel != nil {
				t.Errorf("unexpected selection: %+v", sel)
			}
			if strings.Join(rest, "|") != strings.Join(tt.wantRest, "|") {
				t.Errorf("rest = %v, want %v", rest, tt.wantRest)
			}
		})
	}
}

func TestSplitRootOptions_configRemoteAndApply(t *testing.T) {
	home := setupRootsHome(t)
	dir := filepath.Join(home, ".config", "vmrsync")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	cfgJSON := `{"work": {"local": "~/Sources1", "remote": "/vmrsync/custom"}}`
	if err := os.WriteFile(filepath.Join(dir, "roots.json"), []byte(cfgJSON), 0644); err != nil {
		t.Fatal(err)
	}
	sel, rest, err := SplitRootOptions([]string{"--root", "work"})
	if err != nil || len(rest) != 0 {
		t.Fatalf("SplitRootOptions(--root work) = (%+v, %v, %v)", sel, rest, err)
	}
	cfg := &config.AppConfig{}
	ApplyRootSelection(cfg, sel)
	if cfg.LocalRoot != filepath.Join(home, "Sources1") || cfg.RemoteRoot != "/vmrsync/custom" {
		t.Errorf("cfg = %+v", cfg)
	}
	if got := cfg.EffectiveRemoteRoot(); got != filepath.Join(home, "Sources1") {
		t.Errorf("default EffectiveRemoteRoot = %q, want %q", got, filepath.Join(home, "Sources1"))
	}
	cfg.Staging = true
	if got := cfg.EffectiveRemoteRoot(); got != "/vmrsync/custom" {
		t.Errorf("staging EffectiveRemoteRoot = %q, want /vmrsync/custom", got)
	}
}
