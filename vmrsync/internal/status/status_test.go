package status

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/config"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/inventory"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/remote"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/rsyncrun"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/sshcli"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/syncstate"
)

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func TestRun_localOverviewWithBaselineAndGit(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer RestoreGitDefault()

	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	if err := os.MkdirAll(filepath.Join(proj, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(proj, "a.txt"), "old", 0644)

	snap, _, err := inventory.ScanLocal(proj, inventory.NewMatcher(nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(proj, "a.txt"), "changed content longer", 0644)

	key := syncstate.Key("bridge", "/vmrsync/Sources", root, "proj")
	last := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	if err := syncstate.Save(key, &syncstate.State{
		Version: syncstate.Version, Machine: "bridge", RemoteRoot: "/vmrsync",
		LocalRoot: root, Folder: "proj", LastSync: last, Entries: snap,
	}); err != nil {
		t.Fatal(err)
	}

	ExecGit = func(dir string, args ...string) ([]byte, error) {
		return []byte("## main...origin/main [ahead 1, behind 2]\n M file.txt\n?? new.txt\n"), nil
	}

	cfg := &config.AppConfig{Command: "status", LocalRoot: root}
	var out strings.Builder
	if err := Run(cfg, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"Local machine:",
		"Local root:    " + root,
		"Peer: bridge  Remote: /vmrsync  Local: " + root + "  Folder: proj",
		"Last sync: 2026-12-24T12:00:00Z",
		"Pending local changes since last sync: 1",
		"Git repositories:",
		"proj: branch main, 2 changed, ahead 1, behind 2",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
}

func TestGitSummary_variants(t *testing.T) {
	defer RestoreGitDefault()
	tests := []struct {
		name string
		out  string
		err  error
		want string
	}{
		{
			name: "no dirty no tracking",
			out:  "## dev\n",
			want: "branch dev, 0 changed",
		},
		{
			name: "tracking only ahead",
			out:  "## main...origin/main [ahead 3]\n M a\n",
			want: "branch main, 1 changed, ahead 3, behind 0",
		},
		{
			name: "upstream no divergence",
			out:  "## main...origin/main\n",
			want: "branch main, 0 changed, ahead 0, behind 0",
		},
		{
			name: "git missing",
			err:  errors.New(`exec: "git": executable file not found in $PATH`),
			want: "git not available",
		},
		{
			name: "git error",
			out:  "fatal: not a git repository\n",
			err:  errors.New("exit status 128"),
			want: "git status failed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ExecGit = func(dir string, args ...string) ([]byte, error) {
				return []byte(tt.out), tt.err
			}
			got := gitSummary("/repo")
			if !strings.Contains(got, tt.want) {
				t.Errorf("gitSummary() = %q, want contains %q", got, tt.want)
			}
		})
	}
}

func TestRun_localOverviewEmpty(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	cfg := &config.AppConfig{Command: "status", LocalRoot: root}
	var out strings.Builder
	if err := Run(cfg, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Sync baselines: none", "Git repositories: none"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, out.String())
		}
	}
}

func statusExitErr(code int) error {
	err := exec.Command("sh", "-c", fmt.Sprintf("exit %d", code)).Run()
	return &sshcli.CommandError{Err: err}
}

func statusFakeCheck(dirs map[string]bool) func([]string) error {
	return func(args []string) error {
		cmd := args[len(args)-1]
		for p, exists := range dirs {
			if cmd == sshcli.TestDirCommand(p) {
				if exists {
					return nil
				}
				return statusExitErr(1)
			}
		}
		return fmt.Errorf("unexpected remote test command: %s", cmd)
	}
}

func TestRun_peerStatusShowsPlanAndConflictsWithoutApplying(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer rsyncrun.RestoreExecDefaults()
	defer remote.RestoreDefaults()

	root := filepath.Join(t.TempDir(), "Sources")
	proj := filepath.Join(root, "proj")
	writeFile(t, filepath.Join(proj, "a.txt"), "local", 0644)
	writeFile(t, filepath.Join(proj, "same.txt"), "local version", 0644)

	rsyncrun.ExecSSHCheck = statusFakeCheck(map[string]bool{"/vmrsync/Sources": true, "/vmrsync/Sources/proj": true})
	rsyncrun.ExecSSH = func(args []string) error {
		t.Fatalf("status must not call ssh mutations: %v", args)
		return nil
	}
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		t.Fatalf("status must not call rsync transfers: %v", args)
		return nil
	}
	remote.ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		return []byte(strings.Join([]string{
			"-rw-r--r--              5 2026/12/24 14:19:07 b.txt",
			"-rw-r--r--             13 2026/12/24 14:19:07 same.txt",
		}, "\n")), nil
	}
	remote.ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		if !strings.Contains(string(stdin), "hashfile") {
			t.Fatalf("unexpected script: %s", stdin)
		}
		return []byte("b.txt\x00" + strings.Repeat("b", 64) + "\x00same.txt\x00" + strings.Repeat("d", 64) + "\x00"), nil
	}

	cfg := &config.AppConfig{
		Command: "status", Machine: "bridge", Folder: "proj",
		LocalRoot: root, TimeoutSeconds: 0,
	}
	var out strings.Builder
	if err := Run(cfg, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"Status bridge [proj]:",
		"Baseline: none (first sync)",
		"Note: no baseline yet; the first sync will not delete anything.",
		"Plan: 1 upload(s), 1 download(s), 0 delete remote, 0 delete local, 0 reconcile(s)",
		"[UPLOAD] a.txt",
		"[DOWNLOAD] b.txt",
		"[CONFLICT] same.txt:",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
	key := syncstate.Key("bridge", "/vmrsync/Sources", root, "proj")
	if _, exists, err := syncstate.Load(key); err != nil || exists {
		t.Fatalf("status must not save baseline (exists=%v err=%v)", exists, err)
	}
}
