package syncrun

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
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/syncplan"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/syncstate"
)

func exitErr(code int) error {
	err := exec.Command("sh", "-c", fmt.Sprintf("exit %d", code)).Run()
	return &sshcli.CommandError{Err: err}
}

func fakeCheck(dirs map[string]bool) func([]string) error {
	return func(args []string) error {
		cmd := args[len(args)-1]
		for p, exists := range dirs {
			if cmd == sshcli.TestDirCommand(p) {
				if exists {
					return nil
				}
				return exitErr(1)
			}
		}
		return fmt.Errorf("unexpected remote test command: %s", cmd)
	}
}

func baseConfig(root, folder string) *config.AppConfig {
	return &config.AppConfig{
		Command:        "sync",
		Machine:        "bridge",
		Folder:         folder,
		LocalRoot:      root,
		Staging:        true,
		TimeoutSeconds: 0,
	}
}

func newLocalRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "Sources")
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}
	return root
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func TestRun_dryRunPlanAndNoSideEffects(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer rsyncrun.RestoreExecDefaults()
	defer remote.RestoreDefaults()

	root := newLocalRoot(t)
	proj := filepath.Join(root, "proj")
	writeFile(t, filepath.Join(proj, "local.txt"), "local", 0644)
	writeFile(t, filepath.Join(proj, "ign.tmp"), "ignored", 0644)
	writeFile(t, filepath.Join(proj, "ign.log"), "log", 0644)
	writeFile(t, filepath.Join(proj, ".vmrsyncignore"), "*.tmp\n*.log\n", 0644)

	rsyncrun.ExecSSHCheck = fakeCheck(map[string]bool{"/vmrsync/Sources": true, "/vmrsync/Sources/proj": true})
	rsyncrun.ExecSSH = func(args []string) error {
		t.Fatalf("ExecSSH must not run in dry-run: %v", args)
		return nil
	}
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		t.Fatalf("ExecRsync must not run in dry-run: %v", args)
		return nil
	}

	remoteHash := strings.Repeat("b", 64)
	var listArgs []string
	remote.ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		listArgs = args
		return []byte("-rw-r--r--              4 2026/12/24 14:19:07 remote.txt\n"), nil
	}
	var hashScript string
	remote.ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		script := string(stdin)
		if strings.Contains(script, "hashfile") {
			hashScript = script
			return []byte("remote.txt\x00" + remoteHash + "\x00"), nil
		}
		t.Fatalf("unexpected remote ssh script: %s", script)
		return nil, nil
	}

	cfg := baseConfig(root, "proj")
	cfg.DryRun = true
	var out strings.Builder
	if err := Run(cfg, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"Sync bridge [proj]:",
		"Plan: 2 upload(s), 1 download(s), 0 delete remote, 0 delete local, 0 reconcile(s)",
		"[UPLOAD] local.txt",
		"[UPLOAD] .vmrsyncignore",
		"[DOWNLOAD] remote.txt",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "ign.tmp") || strings.Contains(got, "ign.log") {
		t.Errorf("ignored files leaked into plan:\n%s", got)
	}
	joinedList := strings.Join(listArgs, " ")
	for _, want := range []string{"--exclude=*.tmp", "--exclude=*.log", "--exclude=/.vmrsync-trash/", "bridge:/vmrsync/Sources/proj/"} {
		if !strings.Contains(joinedList, want) {
			t.Errorf("remote list args missing %q: %s", want, joinedList)
		}
	}
	if !strings.Contains(hashScript, "remote.txt") {
		t.Errorf("hash script missing remote.txt:\n%s", hashScript)
	}

	key := syncstate.Key("bridge", "/vmrsync/Sources", root, "proj")
	if _, exists, err := syncstate.Load(key); err != nil || exists {
		t.Fatalf("dry-run must not save baseline (exists=%v, err=%v)", exists, err)
	}
}

func TestRun_uploadsFirstSyncWithTrashArgsAndBaseline(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer rsyncrun.RestoreExecDefaults()
	defer remote.RestoreDefaults()

	root := newLocalRoot(t)
	proj := filepath.Join(root, "proj")
	writeFile(t, filepath.Join(proj, "a.txt"), "hello", 0644)

	rsyncrun.ExecSSHCheck = fakeCheck(map[string]bool{"/vmrsync/Sources": true, "/vmrsync/Sources/proj": false})
	var mkdirArgs []string
	rsyncrun.ExecSSH = func(args []string) error {
		mkdirArgs = append([]string(nil), args...)
		return nil
	}
	remote.ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		t.Fatalf("list should not run when remote folder is missing: %v", args)
		return nil, nil
	}
	var gotArgs []string
	var gotList string
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		gotArgs = append([]string(nil), args...)
		for _, a := range args {
			if strings.HasPrefix(a, "--files-from=") {
				data, err := os.ReadFile(strings.TrimPrefix(a, "--files-from="))
				if err != nil {
					t.Fatalf("read files-from list: %v", err)
				}
				gotList = string(data)
			}
		}
		return nil
	}
	remote.ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		t.Fatalf("unexpected remote ssh script: %s", stdin)
		return nil, nil
	}

	cfg := baseConfig(root, "proj")
	var out strings.Builder
	if err := Run(cfg, &out); err != nil {
		t.Fatal(err)
	}
	if len(mkdirArgs) == 0 || mkdirArgs[len(mkdirArgs)-1] != sshcli.MkdirPCommand("/vmrsync/Sources/proj") {
		t.Errorf("mkdir args = %v", mkdirArgs)
	}
	joined := strings.Join(gotArgs, " ")
	for _, want := range []string{
		"-rlptz", "--protect-args", "--checksum", "--delay-updates", "--backup",
		"--backup-dir=/vmrsync/Sources/.vmrsync-trash/proj/",
		"bridge:/vmrsync/Sources/proj/",
		filepath.ToSlash(proj) + "/",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("upload args missing %q: %s", want, joined)
		}
	}
	if strings.Contains(joined, "--delete") {
		t.Errorf("sync transfer must not use --delete: %s", joined)
	}
	if gotList != "./a.txt\n" {
		t.Errorf("files-from list = %q, want %q", gotList, "./a.txt\n")
	}

	key := syncstate.Key("bridge", "/vmrsync/Sources", root, "proj")
	st, exists, err := syncstate.Load(key)
	if err != nil || !exists {
		t.Fatalf("baseline should exist after success (exists=%v err=%v)", exists, err)
	}
	entry, ok := st.Entries["a.txt"]
	if !ok || entry.Kind != inventory.KindFile || entry.Hash == "" {
		t.Errorf("baseline a.txt = %+v (ok=%v)", entry, ok)
	}
	if st.LastSync.IsZero() {
		t.Error("LastSync should be set")
	}
	if !strings.Contains(out.String(), "Sync complete: 1 upload(s)") {
		t.Errorf("output:\n%s", out.String())
	}
	if strings.Contains(out.String(), "Trash (remote)") {
		t.Errorf("new-file upload should not report trash paths:\n%s", out.String())
	}
}

func TestRun_downloadCreatesMissingLocalFolder(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer rsyncrun.RestoreExecDefaults()
	defer remote.RestoreDefaults()

	root := newLocalRoot(t)
	proj := filepath.Join(root, "proj") // does not exist locally

	rsyncrun.ExecSSHCheck = fakeCheck(map[string]bool{"/vmrsync/Sources": true, "/vmrsync/Sources/proj": true})
	rsyncrun.ExecSSH = func(args []string) error { return nil }
	remoteHash := strings.Repeat("c", 64)
	remote.ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		return []byte("-rwxr-xr-x              3 2026/12/24 14:19:07 b.txt\n"), nil
	}
	remote.ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		if !strings.Contains(string(stdin), "hashfile") {
			t.Fatalf("unexpected script: %s", stdin)
		}
		return []byte("b.txt\x00" + remoteHash + "\x00"), nil
	}
	var gotArgs []string
	folderExistedAtTransfer := false
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		gotArgs = append([]string(nil), args...)
		if info, err := os.Stat(proj); err == nil && info.IsDir() {
			folderExistedAtTransfer = true
		}
		return nil
	}

	cfg := baseConfig(root, "proj")
	var out strings.Builder
	if err := Run(cfg, &out); err != nil {
		t.Fatal(err)
	}
	if !folderExistedAtTransfer {
		t.Error("local folder should exist before download transfer")
	}
	joined := strings.Join(gotArgs, " ")
	for _, want := range []string{
		"bridge:/vmrsync/Sources/proj/",
		strings.TrimRight(proj, "/") + "/",
		"--backup-dir=" + filepath.Dir(func() string {
			d, _ := syncstate.TrashDir(syncstate.Key("bridge", "/vmrsync/Sources", root, "proj"))
			return d
		}()),
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("download args missing %q: %s", want, joined)
		}
	}
	key := syncstate.Key("bridge", "/vmrsync/Sources", root, "proj")
	st, exists, err := syncstate.Load(key)
	if err != nil || !exists {
		t.Fatalf("baseline exists=%v err=%v", exists, err)
	}
	if st.Entries["b.txt"].Hash != remoteHash {
		t.Errorf("baseline b.txt = %+v", st.Entries["b.txt"])
	}
}

func TestRun_conflictAbortsBeforeChanges(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer rsyncrun.RestoreExecDefaults()
	defer remote.RestoreDefaults()

	root := newLocalRoot(t)
	proj := filepath.Join(root, "proj")
	writeFile(t, filepath.Join(proj, "same.txt"), "local version", 0644)

	rsyncrun.ExecSSHCheck = fakeCheck(map[string]bool{"/vmrsync/Sources": true, "/vmrsync/Sources/proj": true})
	rsyncrun.ExecSSH = func(args []string) error {
		t.Fatalf("ExecSSH must not run on conflict: %v", args)
		return nil
	}
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		t.Fatalf("ExecRsync must not run on conflict: %v", args)
		return nil
	}
	remote.ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		return []byte("-rw-r--r--             13 2026/12/24 14:19:07 same.txt\n"), nil
	}
	remote.ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		return []byte("same.txt\x00" + strings.Repeat("d", 64) + "\x00"), nil
	}

	cfg := baseConfig(root, "proj")
	var out strings.Builder
	err := Run(cfg, &out)
	if err == nil || !strings.Contains(err.Error(), "1 conflict") {
		t.Fatalf("want conflict error, got %v", err)
	}
	if !strings.Contains(out.String(), "[CONFLICT] same.txt:") {
		t.Errorf("output missing conflict:\n%s", out.String())
	}
	key := syncstate.Key("bridge", "/vmrsync/Sources", root, "proj")
	if _, exists, lerr := syncstate.Load(key); lerr != nil || exists {
		t.Fatalf("baseline must not be saved on conflict (exists=%v err=%v)", exists, lerr)
	}
}

func TestRun_deleteRemoteToTrash(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer rsyncrun.RestoreExecDefaults()
	defer remote.RestoreDefaults()

	root := newLocalRoot(t)
	proj := filepath.Join(root, "proj")
	if err := os.MkdirAll(proj, 0755); err != nil {
		t.Fatal(err)
	}

	ts := time.Date(2026, 12, 24, 14, 19, 7, 0, time.Local)
	listLine := "-rw-r--r--              4 2026/12/24 14:19:07 gone.txt\n"
	hash := strings.Repeat("a", 64)
	key := syncstate.Key("bridge", "/vmrsync/Sources", root, "proj")
	oldTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	base := &syncstate.State{
		Version: syncstate.Version, Machine: "bridge", RemoteRoot: "/vmrsync/Sources",
		LocalRoot: root, Folder: "proj", LastSync: oldTime,
		Entries: inventory.Snapshot{
			"gone.txt": {Kind: inventory.KindFile, Mode: 0644, Size: 4, MTime: ts.Unix(), Hash: hash},
		},
	}
	if err := syncstate.Save(key, base); err != nil {
		t.Fatal(err)
	}

	rsyncrun.ExecSSHCheck = fakeCheck(map[string]bool{"/vmrsync/Sources": true, "/vmrsync/Sources/proj": true})
	rsyncrun.ExecSSH = func(args []string) error { return nil }
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		t.Fatalf("no transfer expected: %v", args)
		return nil
	}
	remote.ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		return []byte(listLine), nil
	}
	var trashScript string
	remote.ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		script := string(stdin)
		if strings.Contains(script, "hashfile") {
			t.Fatalf("hash should be reused from baseline; script:\n%s", script)
		}
		trashScript = script
		return nil, nil
	}

	cfg := baseConfig(root, "proj")
	var out strings.Builder
	if err := Run(cfg, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(trashScript, "mv '/vmrsync/Sources/proj/gone.txt' '/vmrsync/Sources/.vmrsync-trash/proj/") {
		t.Errorf("trash script:\n%s", trashScript)
	}
	if !strings.Contains(out.String(), "Trash (remote): /vmrsync/Sources/.vmrsync-trash/proj/") {
		t.Errorf("output missing remote trash path:\n%s", out.String())
	}
	st, exists, err := syncstate.Load(key)
	if err != nil || !exists {
		t.Fatalf("baseline exists=%v err=%v", exists, err)
	}
	if _, ok := st.Entries["gone.txt"]; ok {
		t.Error("deleted path should be dropped from baseline")
	}
	if !st.LastSync.After(oldTime) {
		t.Errorf("LastSync not updated: %v", st.LastSync)
	}
}

func TestRun_deleteLocalToLocalTrash(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer rsyncrun.RestoreExecDefaults()
	defer remote.RestoreDefaults()

	root := newLocalRoot(t)
	proj := filepath.Join(root, "proj")
	writeFile(t, filepath.Join(proj, "old.txt"), "old content", 0644)

	snap, _, err := inventory.ScanLocal(proj, inventory.NewMatcher(nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	key := syncstate.Key("bridge", "/vmrsync/Sources", root, "proj")
	if err := syncstate.Save(key, &syncstate.State{
		Version: syncstate.Version, Machine: "bridge", RemoteRoot: "/vmrsync/Sources",
		LocalRoot: root, Folder: "proj", LastSync: time.Unix(1, 0).UTC(), Entries: snap,
	}); err != nil {
		t.Fatal(err)
	}

	rsyncrun.ExecSSHCheck = fakeCheck(map[string]bool{"/vmrsync/Sources": true, "/vmrsync/Sources/proj": true})
	rsyncrun.ExecSSH = func(args []string) error { return nil }
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		t.Fatalf("no transfer expected: %v", args)
		return nil
	}
	remote.ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		return nil, nil // remote deleted old.txt
	}
	remote.ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		t.Fatalf("unexpected remote hash/delete: %s", stdin)
		return nil, nil
	}

	cfg := baseConfig(root, "proj")
	var out strings.Builder
	if err := Run(cfg, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(proj, "old.txt")); !os.IsNotExist(err) {
		t.Fatalf("old.txt should have been moved out of local tree (err=%v)", err)
	}
	trashRoot, err := syncstate.TrashDir(key)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(trashRoot)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected one local trash timestamp dir, entries=%v err=%v", entries, err)
	}
	trashFile := filepath.Join(trashRoot, entries[0].Name(), "old.txt")
	data, err := os.ReadFile(trashFile)
	if err != nil || string(data) != "old content" {
		t.Fatalf("trashed file = %q, err=%v", data, err)
	}
	st, _, err := syncstate.Load(key)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Entries["old.txt"]; ok {
		t.Error("deleted local path should be dropped from baseline")
	}
}

func TestRun_failureKeepsOldBaseline(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer rsyncrun.RestoreExecDefaults()
	defer remote.RestoreDefaults()

	root := newLocalRoot(t)
	proj := filepath.Join(root, "proj")
	if err := os.MkdirAll(proj, 0755); err != nil {
		t.Fatal(err)
	}

	ts := time.Date(2026, 12, 24, 14, 19, 7, 0, time.Local)
	key := syncstate.Key("bridge", "/vmrsync/Sources", root, "proj")
	oldTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	oldState := &syncstate.State{
		Version: syncstate.Version, Machine: "bridge", RemoteRoot: "/vmrsync/Sources",
		LocalRoot: root, Folder: "proj", LastSync: oldTime,
		Entries: inventory.Snapshot{
			"gone.txt": {Kind: inventory.KindFile, Mode: 0644, Size: 4, MTime: ts.Unix(), Hash: strings.Repeat("a", 64)},
		},
	}
	if err := syncstate.Save(key, oldState); err != nil {
		t.Fatal(err)
	}

	rsyncrun.ExecSSHCheck = fakeCheck(map[string]bool{"/vmrsync/Sources": true, "/vmrsync/Sources/proj": true})
	rsyncrun.ExecSSH = func(args []string) error { return nil }
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error { return nil }
	remote.ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		return []byte("-rw-r--r--              4 2026/12/24 14:19:07 gone.txt\n"), nil
	}
	remote.ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		return nil, errors.New("remote delete failed")
	}

	cfg := baseConfig(root, "proj")
	var out strings.Builder
	err := Run(cfg, &out)
	if err == nil || !strings.Contains(err.Error(), "remote delete failed") {
		t.Fatalf("want delete failure, got %v", err)
	}
	st, _, lerr := syncstate.Load(key)
	if lerr != nil {
		t.Fatal(lerr)
	}
	if _, ok := st.Entries["gone.txt"]; !ok {
		t.Error("failed sync must keep old baseline")
	}
	if !st.LastSync.Equal(oldTime) {
		t.Errorf("failed sync must not update LastSync: %v", st.LastSync)
	}
}

func TestRun_noDeleteKeepsBaselineEntry(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer rsyncrun.RestoreExecDefaults()
	defer remote.RestoreDefaults()

	root := newLocalRoot(t)
	proj := filepath.Join(root, "proj")
	if err := os.MkdirAll(proj, 0755); err != nil {
		t.Fatal(err)
	}
	ts := time.Date(2026, 12, 24, 14, 19, 7, 0, time.Local)
	key := syncstate.Key("bridge", "/vmrsync/Sources", root, "proj")
	oldTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := syncstate.Save(key, &syncstate.State{
		Version: syncstate.Version, Machine: "bridge", RemoteRoot: "/vmrsync/Sources",
		LocalRoot: root, Folder: "proj", LastSync: oldTime,
		Entries: inventory.Snapshot{
			"gone.txt": {Kind: inventory.KindFile, Mode: 0644, Size: 4, MTime: ts.Unix(), Hash: strings.Repeat("a", 64)},
		},
	}); err != nil {
		t.Fatal(err)
	}

	rsyncrun.ExecSSHCheck = fakeCheck(map[string]bool{"/vmrsync/Sources": true, "/vmrsync/Sources/proj": true})
	rsyncrun.ExecSSH = func(args []string) error {
		t.Fatalf("no ssh expected with --no-delete: %v", args)
		return nil
	}
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		t.Fatalf("no transfer expected: %v", args)
		return nil
	}
	remote.ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		return []byte("-rw-r--r--              4 2026/12/24 14:19:07 gone.txt\n"), nil
	}
	remote.ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		t.Fatalf("no remote hash/delete expected: %s", stdin)
		return nil, nil
	}

	cfg := baseConfig(root, "proj")
	cfg.NoDelete = true
	var out strings.Builder
	if err := Run(cfg, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "0 delete remote") {
		t.Errorf("output:\n%s", out.String())
	}
	st, _, err := syncstate.Load(key)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Entries["gone.txt"]; !ok {
		t.Error("NoDelete should retain baseline entry")
	}
}

func TestRun_gitExcludedFromSync(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer rsyncrun.RestoreExecDefaults()
	defer remote.RestoreDefaults()

	root := newLocalRoot(t)
	proj := filepath.Join(root, "proj")
	writeFile(t, filepath.Join(proj, ".git", "config"), "git metadata", 0644)
	writeFile(t, filepath.Join(proj, "a.txt"), "real work", 0644)
	rsyncrun.ExecSSHCheck = fakeCheck(map[string]bool{"/vmrsync/Sources": true, "/vmrsync/Sources/proj": true})
	rsyncrun.ExecSSH = func(args []string) error { return nil }
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error { return nil }
	var listArgs []string
	remote.ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		listArgs = args
		return nil, nil
	}
	remote.ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		return nil, nil
	}

	cfg := baseConfig(root, "proj")
	cfg.DryRun = true
	var out strings.Builder
	if err := Run(cfg, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if strings.Contains(got, ".git") {
		t.Errorf("git metadata should not appear in plan or warnings:\n%s", got)
	}
	if !strings.Contains(got, "[UPLOAD] a.txt") {
		t.Errorf("a.txt should still be uploaded:\n%s", got)
	}
	if !strings.Contains(strings.Join(listArgs, " "), "--exclude=.git/") {
		t.Errorf("remote listing should exclude .git/: %v", listArgs)
	}
}

func TestPrintPlan_omitsReconcileDetails(t *testing.T) {
	insp := &Inspection{
		Folder:     "proj",
		LocalPath:  "/local/proj",
		RemotePath: "/vmrsync/Sources/proj",
		Plan: syncplan.Result{
			Reconciles: []syncplan.Op{{Path: "same.txt"}},
		},
	}
	cfg := &config.AppConfig{Machine: "bridge", DryRun: true}
	var out strings.Builder
	printPlan(cfg, insp, &out)
	if strings.Contains(out.String(), "[RECONCILE]") || strings.Contains(out.String(), "same.txt") {
		t.Errorf("reconcile details should be omitted:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "1 reconcile(s)") {
		t.Errorf("summary should keep reconcile count:\n%s", out.String())
	}
}

func TestStoredExcludesReused(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer rsyncrun.RestoreExecDefaults()
	defer remote.RestoreDefaults()

	root := newLocalRoot(t)
	proj := filepath.Join(root, "proj")
	writeFile(t, filepath.Join(proj, "a.log"), "log", 0644)
	writeFile(t, filepath.Join(proj, "a.txt"), "txt", 0644)

	key := syncstate.Key("bridge", "/vmrsync/Sources", root, "proj")
	if err := syncstate.Save(key, &syncstate.State{
		Version: syncstate.Version, Machine: "bridge", RemoteRoot: "/vmrsync/Sources",
		LocalRoot: root, Folder: "proj", LastSync: time.Unix(1, 0).UTC(),
		Excludes: []string{"*.log"}, Entries: inventory.Snapshot{},
	}); err != nil {
		t.Fatal(err)
	}
	rsyncrun.ExecSSHCheck = fakeCheck(map[string]bool{"/vmrsync/Sources": true, "/vmrsync/Sources/proj": false})
	rsyncrun.ExecSSH = func(args []string) error { return nil }
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error { return nil }
	remote.ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) { return nil, nil }
	remote.ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) { return nil, nil }

	cfg := baseConfig(root, "proj")
	cfg.DryRun = true
	var out strings.Builder
	if err := Run(cfg, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "a.log") {
		t.Errorf("stored exclude should hide a.log:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "[UPLOAD] a.txt") {
		t.Errorf("a.txt should be planned:\n%s", out.String())
	}
}

func TestRun_directDefaultPaths(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer rsyncrun.RestoreExecDefaults()
	defer remote.RestoreDefaults()

	root := newLocalRoot(t)
	proj := filepath.Join(root, "proj")
	writeFile(t, filepath.Join(proj, "a.txt"), "local", 0644)

	rsyncrun.ExecSSHCheck = fakeCheck(map[string]bool{root: true, proj: true})
	rsyncrun.ExecSSH = func(args []string) error { return nil }
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error { return nil }
	var listArgs []string
	remote.ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		listArgs = args
		return nil, nil
	}
	remote.ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		return nil, nil
	}

	cfg := baseConfig(root, "proj")
	cfg.Staging = false
	cfg.DryRun = true
	var out strings.Builder
	if err := Run(cfg, &out); err != nil {
		t.Fatal(err)
	}
	wantRemote := "bridge:" + filepath.ToSlash(proj) + "/"
	if !strings.Contains(strings.Join(listArgs, " "), wantRemote) {
		t.Errorf("direct list args missing %q: %v", wantRemote, listArgs)
	}
	if !strings.Contains(out.String(), wantRemote) {
		t.Errorf("output missing direct remote %q:\n%s", wantRemote, out.String())
	}
	if !strings.Contains(strings.Join(listArgs, " "), "--exclude=/.vmrsync-trash/") {
		t.Errorf("direct listing should exclude trash: %v", listArgs)
	}
}

func TestInspect_missingRemoteRootMessage(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	defer rsyncrun.RestoreExecDefaults()

	root := newLocalRoot(t)
	rsyncrun.ExecSSHCheck = fakeCheck(map[string]bool{
		root:               false,
		"/vmrsync/Sources": false,
	})

	t.Run("direct default does not suggest prepare", func(t *testing.T) {
		cfg := baseConfig(root, "proj")
		cfg.Staging = false
		_, err := Inspect(cfg)
		if err == nil {
			t.Fatal("expected error for missing remote root")
		}
		if strings.Contains(err.Error(), "vmrsync prepare") {
			t.Errorf("direct mode should not suggest prepare: %v", err)
		}
		want := fmt.Sprintf("directory %s does not exist on bridge", root)
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	})

	t.Run("staging suggests prepare", func(t *testing.T) {
		cfg := baseConfig(root, "proj")
		cfg.Staging = true
		_, err := Inspect(cfg)
		if err == nil {
			t.Fatal("expected error for missing remote root")
		}
		for _, want := range []string{"directory /vmrsync/Sources does not exist on bridge", "Run: vmrsync prepare bridge"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("err = %v, want %q", err, want)
			}
		}
	})
}

func TestWriteFilesFromListAndCopyPath(t *testing.T) {
	dir := t.TempDir()
	list := filepath.Join(dir, "list")
	if err := writeFilesFromList(list, []string{"a", "sub/blob b"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "./a\n./sub/blob b\n" {
		t.Errorf("list = %q", data)
	}
	if err := writeFilesFromList(list, []string{"bad\nname"}); err == nil {
		t.Error("newline path should be rejected")
	}

	src := filepath.Join(dir, "src", "file.txt")
	writeFile(t, src, "hello", 0640)
	dst := filepath.Join(dir, "dst", "file.txt")
	if err := copyPath(src, dst); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(dst)
	if err != nil || string(data) != "hello" {
		t.Fatalf("copyPath = %q err=%v", data, err)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0640 {
		t.Errorf("copyPath mode = %o, want 640", info.Mode().Perm())
	}
}
