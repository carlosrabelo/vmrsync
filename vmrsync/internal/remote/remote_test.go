package remote

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestParseMode(t *testing.T) {
	tests := map[string]uint32{
		"rwxr-xr-x": 0755,
		"rw-r--r--": 0644,
		"rw-------": 0600,
		"rwxrwsr-x": 0775, // setgid: lower execute bit stays
		"rwSr--r--": 0644, // setuid without execute
	}
	for in, want := range tests {
		if got := parseMode(in); got != want {
			t.Errorf("parseMode(%q) = %o, want %o", in, got, want)
		}
	}
}

func TestList_parsesAndPassesExcludes(t *testing.T) {
	var gotArgs []string
	ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		gotArgs = args
		return []byte(strings.Join([]string{
			"drwxrwxr-x            120 2026/12/24 14:19:07 .",
			"-rwxr-xr-x              5 2026/12/24 14:19:07 a.txt",
			"-rw-rw-r--              1,234 2026/12/24 14:19:07 with space.txt",
			"lrwxrwxrwx              5 2026/12/24 14:19:07 link -> a.txt",
			"drwxrwxr-x             40 2026/12/24 14:19:07 sub",
			"-rw-rw-r--              1 2026/12/24 14:19:07 sub/b.log",
			"prw-rw-r--              0 2026/12/24 14:19:07 pipe",
			"",
		}, "\n")), nil
	}
	defer RestoreDefaults()

	snap, warnings, err := List(context.Background(), "bridge", "/vmrsync/proj", []string{"-o", "BatchMode=yes"}, []string{"*.log", "node_modules/"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := snap["."]; ok {
		t.Error("root entry should be skipped")
	}
	if _, ok := snap["pipe"]; ok {
		t.Error("special file should not be in snapshot")
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "pipe") {
		t.Errorf("warnings = %v", warnings)
	}
	if e := snap["a.txt"]; e.Kind != "file" || e.Mode != 0755 || e.Size != 5 || e.Hash != "" {
		t.Errorf("a.txt = %+v", e)
	}
	if e := snap["with space.txt"]; e.Size != 1234 {
		t.Errorf("comma size parse = %+v", e)
	}
	if e := snap["link"]; e.Kind != "symlink" || e.Link != "a.txt" {
		t.Errorf("link = %+v", e)
	}
	if e := snap["sub"]; e.Kind != "dir" || e.Mode != 0775 {
		t.Errorf("sub = %+v", e)
	}

	joined := strings.Join(gotArgs, " ")
	for _, want := range []string{"--list-only", "--exclude=*.log", "--exclude=node_modules/", "bridge:/vmrsync/proj/", "-e ssh"} {
		if !strings.Contains(joined, want) {
			t.Errorf("rsync list args missing %q: %s", want, joined)
		}
	}
}

func TestList_rejectsUnexpectedLine(t *testing.T) {
	ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		return []byte("garbage line\n"), nil
	}
	defer RestoreDefaults()
	_, _, err := List(context.Background(), "bridge", "/vmrsync", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "unexpected rsync listing") {
		t.Fatalf("want parse error, got %v", err)
	}
}

func TestList_propagatesCommandError(t *testing.T) {
	ExecRsyncOutput = func(ctx context.Context, args []string) ([]byte, error) {
		return nil, fmt.Errorf("boom")
	}
	defer RestoreDefaults()
	_, _, err := List(context.Background(), "bridge", "/vmrsync", nil, nil)
	if err == nil {
		t.Fatal("want error")
	}
}

func TestHashFiles_scriptAndOutput(t *testing.T) {
	var gotArgs []string
	var gotScript string
	hashA := strings.Repeat("a", 64)
	hashB := strings.Repeat("b", 64)
	ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		gotArgs = args
		gotScript = string(stdin)
		return []byte("a file.txt\x00" + hashA + "\x00it's.txt\x00" + hashB + "\x00"), nil
	}
	defer RestoreDefaults()

	got, err := HashFiles(context.Background(), "bridge", "/vmrsync/proj", []string{"-o", "BatchMode=yes"}, []string{"a file.txt", "it's.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if got["a file.txt"] != hashA || got["it's.txt"] != hashB {
		t.Errorf("hashes = %v", got)
	}
	joinedArgs := strings.Join(gotArgs, " ")
	for _, want := range []string{"BatchMode=yes", "bridge", "sh -s"} {
		if !strings.Contains(joinedArgs, want) {
			t.Errorf("ssh args missing %q: %v", want, gotArgs)
		}
	}
	for _, want := range []string{"sha256sum", "shasum", "cd '/vmrsync/proj'", "'a file.txt'", `'it'"'"'s.txt'`} {
		if !strings.Contains(gotScript, want) {
			t.Errorf("script missing %q:\n%s", want, gotScript)
		}
	}
}

func TestHashFiles_invalidAndMissingOutput(t *testing.T) {
	ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		return []byte("a.txt\x00not-a-hash\x00"), nil
	}
	defer RestoreDefaults()
	if _, err := HashFiles(context.Background(), "bridge", "/vmrsync", nil, []string{"a.txt"}); err == nil {
		t.Fatal("want invalid hash error")
	}

	ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		return []byte("other.txt\x00" + strings.Repeat("a", 64) + "\x00"), nil
	}
	if _, err := HashFiles(context.Background(), "bridge", "/vmrsync", nil, []string{"a.txt"}); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("want missing hash error, got %v", err)
	}
}

func TestHashFiles_rejectsTraversal(t *testing.T) {
	if _, err := HashFiles(context.Background(), "bridge", "/vmrsync", nil, []string{"../secret"}); err == nil {
		t.Fatal("want traversal error")
	}
}

func TestTrashDelete_script(t *testing.T) {
	var gotScript string
	ExecSSHStream = func(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
		gotScript = string(stdin)
		return nil, nil
	}
	defer RestoreDefaults()

	err := TrashDelete(context.Background(), "bridge", "/vmrsync/proj", "/vmrsync/.vmrsync-trash/proj/ts",
		nil, []string{"a b.txt", "sub/it's.txt", "olddir"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"set -e",
		"mkdir -p '/vmrsync/.vmrsync-trash/proj/ts'",
		"mkdir -p '/vmrsync/.vmrsync-trash/proj/ts/sub'",
		"mv '/vmrsync/proj/olddir' '/vmrsync/.vmrsync-trash/proj/ts/olddir'",
		"mv '/vmrsync/proj/a b.txt' '/vmrsync/.vmrsync-trash/proj/ts/a b.txt'",
		`mv '/vmrsync/proj/sub/it'"'"'s.txt' '/vmrsync/.vmrsync-trash/proj/ts/sub/it'"'"'s.txt'`,
	} {
		if !strings.Contains(gotScript, want) {
			t.Errorf("script missing %q:\n%s", want, gotScript)
		}
	}

	if err := TrashDelete(context.Background(), "bridge", "/vmrsync/proj", "/t", nil, []string{"../x"}); err == nil {
		t.Fatal("want traversal error")
	}
}
