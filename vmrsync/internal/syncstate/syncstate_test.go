package syncstate

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/inventory"
)

func TestKey_distinctByScope(t *testing.T) {
	base := Key("bridge", "/vmrsync", "/home/u/Sources", "proj")
	if base == Key("other", "/vmrsync", "/home/u/Sources", "proj") ||
		base == Key("bridge", "/other", "/home/u/Sources", "proj") ||
		base == Key("bridge", "/vmrsync", "/home/u/Work", "proj") ||
		base == Key("bridge", "/vmrsync", "/home/u/Sources", "other") {
		t.Fatal("key must change with every scope field")
	}
	if Key("bridge", "/vmrsync", "/home/u/Sources", "proj") != base {
		t.Fatal("key must be deterministic")
	}
}

func TestLoadSave_roundTrip(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	key := Key("bridge", "/vmrsync", "/home/u/Sources", "proj")

	st, exists, err := Load(key)
	if err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("missing baseline should report exists=false")
	}
	if st.Entries == nil {
		t.Fatal("missing baseline should initialize empty entries")
	}

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	want := &State{
		Version:    Version,
		Machine:    "bridge",
		RemoteRoot: "/vmrsync",
		LocalRoot:  "/home/u/Sources",
		Folder:     "proj",
		LastSync:   now,
		Excludes:   []string{"*.log", "node_modules/"},
		Entries: inventory.Snapshot{
			"a.txt":    {Kind: inventory.KindFile, Mode: 0644, Size: 5, MTime: 123, Hash: strings.Repeat("a", 64)},
			"sub":      {Kind: inventory.KindDir, Mode: 0755},
			"sub/link": {Kind: inventory.KindSymlink, Mode: 0777, Link: "a.txt"},
		},
	}
	if err := Save(key, want); err != nil {
		t.Fatal(err)
	}

	p, err := StatePath(key)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("state file mode = %o, want 600", info.Mode().Perm())
	}

	got, exists, err := Load(key)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("baseline should exist after Save")
	}
	if !got.LastSync.Equal(now) {
		t.Errorf("LastSync = %v, want %v", got.LastSync, now)
	}
	if !reflect.DeepEqual(got.Excludes, want.Excludes) {
		t.Errorf("Excludes = %v, want %v", got.Excludes, want.Excludes)
	}
	if !reflect.DeepEqual(got.Entries, want.Entries) {
		t.Errorf("Entries = %+v, want %+v", got.Entries, want.Entries)
	}
}

func TestList_sortedAndUsesXDG(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_STATE_HOME", xdg)

	states := []*State{
		{Machine: "zeta", RemoteRoot: "/vmrsync", LocalRoot: "/l", Folder: "", LastSync: time.Unix(1, 0)},
		{Machine: "alpha", RemoteRoot: "/vmrsync", LocalRoot: "/l", Folder: "b"},
		{Machine: "alpha", RemoteRoot: "/vmrsync", LocalRoot: "/l", Folder: "a"},
	}
	for _, st := range states {
		key := Key(st.Machine, st.RemoteRoot, st.LocalRoot, st.Folder)
		if err := Save(key, st); err != nil {
			t.Fatal(err)
		}
	}
	// Unrelated file in state dir should be ignored.
	dir, err := StateDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}

	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("List() len = %d, want 3", len(list))
	}
	got := []string{list[0].Machine + "/" + list[0].Folder, list[1].Machine + "/" + list[1].Folder, list[2].Machine + "/" + list[2].Folder}
	want := []string{"alpha/a", "alpha/b", "zeta/"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
	if !strings.HasPrefix(dir, xdg) {
		t.Errorf("state dir %q should live under XDG_STATE_HOME %q", dir, xdg)
	}
}

func TestLoad_rejectsUnknownVersion(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	key := Key("m", "/vmrsync", "/l", "")
	dir, err := StateDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, key+".json"), []byte(`{"version":99}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(key); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("want version error, got %v", err)
	}
}
