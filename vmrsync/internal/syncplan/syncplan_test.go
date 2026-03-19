package syncplan

import (
	"reflect"
	"testing"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/inventory"
)

func file(hash string, mode uint32) inventory.Entry {
	return inventory.Entry{Kind: inventory.KindFile, Mode: mode, Size: int64(len(hash)), Hash: hash}
}

func dir(mode uint32) inventory.Entry {
	return inventory.Entry{Kind: inventory.KindDir, Mode: mode}
}

func TestBuild_firstSync(t *testing.T) {
	local := inventory.Snapshot{
		"only-local.txt": file("l1", 0644),
		"same.txt":       file("same", 0644),
		"diff.txt":       file("local", 0644),
	}
	remote := inventory.Snapshot{
		"only-remote.txt": file("r1", 0644),
		"same.txt":        file("same", 0644),
		"diff.txt":        file("remote", 0644),
	}
	res := Build(nil, local, remote, Options{HasBaseline: false})

	if got := opPaths(res.Uploads); !reflect.DeepEqual(got, []string{"only-local.txt"}) {
		t.Errorf("uploads = %v", got)
	}
	if got := opPaths(res.Downloads); !reflect.DeepEqual(got, []string{"only-remote.txt"}) {
		t.Errorf("downloads = %v", got)
	}
	if got := opPaths(res.Reconciles); !reflect.DeepEqual(got, []string{"same.txt"}) {
		t.Errorf("reconciles = %v", got)
	}
	if len(res.Conflicts) != 1 || res.Conflicts[0].Path != "diff.txt" {
		t.Errorf("conflicts = %+v", res.Conflicts)
	}
	if len(res.DeletesLocal) != 0 || len(res.DeletesRemote) != 0 {
		t.Errorf("first sync must not delete: local=%v remote=%v", res.DeletesLocal, res.DeletesRemote)
	}
	if res.NextEntries["only-local.txt"].Hash != "l1" || res.NextEntries["only-remote.txt"].Hash != "r1" {
		t.Errorf("next entries missing uploaded/downloaded paths: %+v", res.NextEntries)
	}
}

func TestBuild_baselineMatrix(t *testing.T) {
	base := inventory.Snapshot{
		"unchanged.txt": file("u", 0644),
		"local-change":  file("a", 0644),
		"remote-change": file("b", 0644),
		"both-same":     file("x", 0644),
		"both-diff":     file("x", 0644),
		"del-remote":    file("d1", 0644),
		"del-local":     file("d2", 0644),
		"both-del":      file("d3", 0644),
		"del-vs-mod":    file("m1", 0644),
		"mod-vs-del":    file("m2", 0644),
		"mode-local":    file("mod", 0644),
		"mode-diff":     file("mod2", 0644),
	}
	local := inventory.Snapshot{
		"unchanged.txt": file("u", 0644),
		"local-change":  file("a2", 0644),
		"remote-change": file("b", 0644),
		"both-same":     file("y", 0644),
		"both-diff":     file("local", 0644),
		"del-local":     file("d2", 0644),
		"del-vs-mod":    file("m1x", 0644),
		"mod-vs-del":    file("m2", 0644),
		"mode-local":    file("mod", 0755),
		"mode-diff":     file("mod2", 0600),
	}
	remote := inventory.Snapshot{
		"unchanged.txt": file("u", 0644),
		"local-change":  file("a", 0644),
		"remote-change": file("b2", 0644),
		"both-same":     file("y", 0644),
		"both-diff":     file("remote", 0644),
		"del-remote":    file("d1", 0644),
		"mod-vs-del":    file("m2x", 0644),
		"mode-local":    file("mod", 0644),
		"mode-diff":     file("mod2", 0755),
	}
	res := Build(base, local, remote, Options{HasBaseline: true})

	if got := opPaths(res.Uploads); !reflect.DeepEqual(got, []string{"local-change", "mode-local"}) {
		t.Errorf("uploads = %v", got)
	}
	if got := opPaths(res.Downloads); !reflect.DeepEqual(got, []string{"mod-vs-del", "remote-change"}) {
		t.Errorf("downloads = %v", got)
	}
	if got := opPaths(res.Reconciles); !reflect.DeepEqual(got, []string{"both-same"}) {
		t.Errorf("reconciles = %v", got)
	}
	if got := res.DeletesRemote; !reflect.DeepEqual(got, []string{"del-remote"}) {
		t.Errorf("deletesRemote = %v", got)
	}
	if got := res.DeletesLocal; !reflect.DeepEqual(got, []string{"del-local"}) {
		t.Errorf("deletesLocal = %v", got)
	}

	wantConflicts := []string{"both-diff", "del-vs-mod", "mode-diff"}
	var gotConflicts []string
	for _, c := range res.Conflicts {
		gotConflicts = append(gotConflicts, c.Path)
	}
	if !reflect.DeepEqual(gotConflicts, wantConflicts) {
		t.Errorf("conflicts = %v, want %v", gotConflicts, wantConflicts)
	}

	if _, ok := res.NextEntries["both-del"]; ok {
		t.Error("both-deleted path should be dropped from baseline")
	}
	if _, ok := res.NextEntries["del-remote"]; ok {
		t.Error("deleted remote path should be dropped from baseline")
	}
	if res.NextEntries["unchanged.txt"].Hash != "u" {
		t.Error("unchanged entry should carry baseline")
	}
	if res.NextEntries["local-change"].Hash != "a2" {
		t.Errorf("local-change baseline = %+v", res.NextEntries["local-change"])
	}
	if res.NextEntries["remote-change"].Hash != "b2" {
		t.Errorf("remote-change baseline = %+v", res.NextEntries["remote-change"])
	}
}

func TestBuild_addedBothSides(t *testing.T) {
	base := inventory.Snapshot{}
	local := inventory.Snapshot{"same": file("s", 0644), "diff": file("a", 0644)}
	remote := inventory.Snapshot{"same": file("s", 0644), "diff": file("b", 0644)}
	res := Build(base, local, remote, Options{HasBaseline: true})
	if got := opPaths(res.Reconciles); !reflect.DeepEqual(got, []string{"same"}) {
		t.Errorf("reconciles = %v", got)
	}
	if len(res.Conflicts) != 1 || res.Conflicts[0].Path != "diff" {
		t.Errorf("conflicts = %+v", res.Conflicts)
	}
}

func TestBuild_noDeleteKeepsBaseline(t *testing.T) {
	base := inventory.Snapshot{"a": file("a", 0644), "d": dir(0755)}
	local := inventory.Snapshot{"d": dir(0755)}
	remote := inventory.Snapshot{"a": file("a", 0644), "d": dir(0755)}
	res := Build(base, local, remote, Options{HasBaseline: true, NoDelete: true})
	if len(res.DeletesLocal) != 0 || len(res.DeletesRemote) != 0 {
		t.Errorf("NoDelete must suppress deletes: %v %v", res.DeletesLocal, res.DeletesRemote)
	}
	if _, ok := res.NextEntries["a"]; !ok {
		t.Error("NoDelete should keep baseline entry for pending deletion")
	}
}

func TestBuild_directoryDeleteSuppressedByChildConflict(t *testing.T) {
	base := inventory.Snapshot{
		"proj":       dir(0755),
		"proj/a.txt": file("a", 0644),
		"proj/b.txt": file("b", 0644),
	}
	local := inventory.Snapshot{} // proj deleted locally
	remote := inventory.Snapshot{
		"proj":       dir(0755),
		"proj/a.txt": file("a2", 0644), // changed remotely -> conflict
		"proj/b.txt": file("b", 0644),
	}
	res := Build(base, local, remote, Options{HasBaseline: true})
	if len(res.Conflicts) != 1 || res.Conflicts[0].Path != "proj/a.txt" {
		t.Fatalf("conflicts = %+v", res.Conflicts)
	}
	for _, p := range res.DeletesRemote {
		if p == "proj" || p == "proj/b.txt" || p == "proj/a.txt" {
			t.Errorf("delete %q should be suppressed with conflict under directory", p)
		}
	}
}

func TestBuild_directoryDeletedVsRemoteNewChild(t *testing.T) {
	base := inventory.Snapshot{"proj": dir(0755), "proj/a": file("a", 0644)}
	local := inventory.Snapshot{}
	remote := inventory.Snapshot{"proj": dir(0755), "proj/a": file("a", 0644), "proj/new": file("n", 0644)}
	res := Build(base, local, remote, Options{HasBaseline: true})
	// proj/new appears remote-added under a locally deleted directory.
	found := false
	for _, c := range res.Conflicts {
		if c.Path == "proj/new" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected conflict for remote new child under deleted dir, got %+v", res.Conflicts)
	}
}

func TestBuild_symlinkChange(t *testing.T) {
	base := inventory.Snapshot{"l": {Kind: inventory.KindSymlink, Link: "a"}}
	local := inventory.Snapshot{"l": {Kind: inventory.KindSymlink, Link: "b"}}
	remote := inventory.Snapshot{"l": {Kind: inventory.KindSymlink, Link: "a"}}
	res := Build(base, local, remote, Options{HasBaseline: true})
	if got := opPaths(res.Uploads); !reflect.DeepEqual(got, []string{"l"}) {
		t.Errorf("uploads = %v", got)
	}
}

func TestBuild_pathTypeChangeUpload(t *testing.T) {
	base := inventory.Snapshot{"x": file("a", 0644)}
	local := inventory.Snapshot{"x": dir(0755)}
	remote := inventory.Snapshot{"x": file("a", 0644)}
	res := Build(base, local, remote, Options{HasBaseline: true})
	if len(res.Uploads) != 1 {
		t.Errorf("local file->dir change should upload: %+v", res.Uploads)
	}
}

func TestTopmostDeletePaths(t *testing.T) {
	got := TopmostDeletePaths([]string{"proj/a.txt", "proj/sub", "proj/sub/b", "other.txt", "proj"})
	want := []string{"other.txt", "proj"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TopmostDeletePaths = %v, want %v", got, want)
	}
}

func opPaths(ops []Op) []string {
	out := make([]string, len(ops))
	for i, op := range ops {
		out[i] = op.Path
	}
	return out
}
