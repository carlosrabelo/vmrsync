package inventory

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMatcher(t *testing.T) {
	m := NewMatcher([]string{
		"node_modules/",
		"*.log",
		"src/build/",
		"/root.txt",
		"**/cache",
		"docs/*.tmp",
	})

	tests := []struct {
		path  string
		isDir bool
		want  bool
	}{
		{"node_modules", true, true},
		{"node_modules", false, false},
		{"app/node_modules", true, true},
		{"app/node_modules/pkg/index.js", false, true},
		{"a.log", false, true},
		{"deep/x/a.log", false, true},
		{"cosmetic.log", true, true},
		{"src/build", true, true},
		{"src/build/out.bin", false, true},
		{"src/build", false, false},
		{"other/src/build", true, false},
		{"root.txt", false, true},
		{"root.txt", true, true},
		{"nested/root.txt", false, false},
		{"cache", true, true},
		{"x/cache", true, true},
		{"x/cache/file", false, true},
		{"docs/a.tmp", false, true},
		{"docs/sub/a.tmp", false, false},
		{"README.md", false, false},
	}
	for _, tt := range tests {
		if got := m.Match(tt.path, tt.isDir); got != tt.want {
			t.Errorf("Match(%q, dir=%v) = %v, want %v", tt.path, tt.isDir, got, tt.want)
		}
	}
	if NewMatcher(nil).Match("anything", false) {
		t.Error("nil pattern matcher should match nothing")
	}
}

func TestScanLocal_snapshotAndHash(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a.txt"), "hello", 0644)
	mustWrite(t, filepath.Join(dir, "run.sh"), "#!/bin/sh\n", 0755)
	mustWrite(t, filepath.Join(dir, "keep.log"), "log", 0644)
	mustWrite(t, filepath.Join(dir, "sub", "b.txt"), "b", 0644)
	mustWrite(t, filepath.Join(dir, "node_modules", "x.js"), "x", 0644)
	if err := os.MkdirAll(filepath.Join(dir, "empty"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.txt", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}

	matcher := NewMatcher([]string{"*.log", "node_modules/"})
	snap, warnings, err := ScanLocal(dir, matcher, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
	if _, ok := snap["keep.log"]; ok {
		t.Error("keep.log should be ignored")
	}
	if _, ok := snap["node_modules"]; ok {
		t.Error("node_modules should be ignored")
	}
	if e := snap["empty"]; e.Kind != KindDir {
		t.Errorf("empty kind = %q, want dir", e.Kind)
	}
	if e := snap["run.sh"]; e.Mode != 0755 {
		t.Errorf("run.sh mode = %o, want 755", e.Mode)
	}
	a := snap["a.txt"]
	if a.Kind != KindFile || a.Hash == "" || a.Size != 5 {
		t.Errorf("a.txt entry = %+v", a)
	}
	wantHash, err := HashFile(filepath.Join(dir, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if a.Hash != wantHash {
		t.Errorf("a.txt hash = %q, want %q", a.Hash, wantHash)
	}
	link := snap["link"]
	if link.Kind != KindSymlink || link.Link != "a.txt" {
		t.Errorf("link entry = %+v", link)
	}
	if _, ok := snap["sub/b.txt"]; !ok {
		t.Error("nested file missing from snapshot")
	}
}

func TestScanLocal_reusesHashFromBaseOnQuickMatch(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a.txt"), "hello", 0644)
	info, err := os.Stat(filepath.Join(dir, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	base := Snapshot{
		"a.txt": {
			Kind:  KindFile,
			Mode:  0644,
			Size:  5,
			MTime: info.ModTime().Unix(),
			Hash:  strings.Repeat("a", 64),
		},
	}
	snap, _, err := ScanLocal(dir, NewMatcher(nil), base)
	if err != nil {
		t.Fatal(err)
	}
	if got := snap["a.txt"].Hash; got != base["a.txt"].Hash {
		t.Errorf("hash = %q, want reused baseline hash %q", got, base["a.txt"].Hash)
	}

	base["a.txt"] = Entry{Kind: KindFile, Mode: 0644, Size: 99, MTime: info.ModTime().Unix(), Hash: base["a.txt"].Hash}
	snap, _, err = ScanLocal(dir, NewMatcher(nil), base)
	if err != nil {
		t.Fatal(err)
	}
	if got := snap["a.txt"].Hash; got == base["a.txt"].Hash {
		t.Error("hash should be recomputed when size differs from baseline")
	}
}

func TestScanLocal_specialFileWarning(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("unix sockets unavailable: %v", err)
	}
	defer func() { _ = ln.Close() }()

	snap, warnings, err := ScanLocal(dir, NewMatcher(nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := snap["sock"]; ok {
		t.Error("socket should not be in snapshot")
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "sock") {
		t.Errorf("warnings = %v, want socket warning", warnings)
	}
}

func TestScanLocal_rejectsNewlineFilename(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "bad\nname"), "x", 0644)
	_, _, err := ScanLocal(dir, NewMatcher(nil), nil)
	if err == nil || !strings.Contains(err.Error(), "newline") {
		t.Fatalf("want newline error, got %v", err)
	}
}

func mustWrite(t *testing.T, path, data string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
}
