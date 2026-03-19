package syncplan

import (
	"fmt"
	"sort"
	"strings"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/inventory"
)

type Options struct {
	HasBaseline bool
	NoDelete    bool
}

type Op struct {
	Path  string
	Entry inventory.Entry
}

type Conflict struct {
	Path   string
	Reason string
}

type Result struct {
	Uploads       []Op
	Downloads     []Op
	DeletesRemote []string
	DeletesLocal  []string
	Reconciles    []Op
	Conflicts     []Conflict
	NextEntries   inventory.Snapshot
}

func (r Result) HasChanges() bool {
	return len(r.Uploads) > 0 || len(r.Downloads) > 0 ||
		len(r.DeletesRemote) > 0 || len(r.DeletesLocal) > 0
}

type sideState int

const (
	stAbsent sideState = iota
	stUnchanged
	stChanged
	stAdded
	stDeleted
	stGoneByAncestor
)

func (s sideState) String() string {
	switch s {
	case stAbsent:
		return "absent"
	case stUnchanged:
		return "unchanged"
	case stChanged:
		return "changed"
	case stAdded:
		return "added"
	case stDeleted:
		return "deleted"
	case stGoneByAncestor:
		return "goneByAncestor"
	default:
		return "unknown"
	}
}

func classify(baseE inventory.Entry, hasBase bool, curE inventory.Entry, hasCur bool, ancestorDeleted bool) sideState {
	if hasBase {
		if !hasCur {
			return stDeleted
		}
		if inventory.Equal(baseE, curE) {
			return stUnchanged
		}
		return stChanged
	}
	if hasCur {
		return stAdded
	}
	if ancestorDeleted {
		return stGoneByAncestor
	}
	return stAbsent
}

func hasAncestor(p string, dirs map[string]struct{}) bool {
	for i := strings.LastIndexByte(p, '/'); i > 0; i = strings.LastIndexByte(p[:i], '/') {
		if _, ok := dirs[p[:i]]; ok {
			return true
		}
	}
	return false
}

func depth(p string) int {
	return strings.Count(p, "/")
}

// Build computes the pure 3-way plan from baseline, local, and remote snapshots.
func Build(base, local, remote inventory.Snapshot, opts Options) Result {
	res := Result{NextEntries: inventory.Snapshot{}}

	if base == nil {
		base = inventory.Snapshot{}
	}
	if local == nil {
		local = inventory.Snapshot{}
	}
	if remote == nil {
		remote = inventory.Snapshot{}
	}

	localDeletedDirs := map[string]struct{}{}
	remoteDeletedDirs := map[string]struct{}{}
	if opts.HasBaseline {
		for p, be := range base {
			if be.Kind != inventory.KindDir {
				continue
			}
			if _, ok := local[p]; !ok {
				localDeletedDirs[p] = struct{}{}
			}
			if _, ok := remote[p]; !ok {
				remoteDeletedDirs[p] = struct{}{}
			}
		}
	}

	paths := map[string]struct{}{}
	for p := range base {
		paths[p] = struct{}{}
	}
	for p := range local {
		paths[p] = struct{}{}
	}
	for p := range remote {
		paths[p] = struct{}{}
	}

	deleteKinds := map[string]inventory.Kind{}

	all := make([]string, 0, len(paths))
	for p := range paths {
		all = append(all, p)
	}
	sort.Strings(all)

	for _, p := range all {
		baseE, hasBase := base[p]
		localE, hasLocal := local[p]
		remoteE, hasRemote := remote[p]

		var ls, rs sideState
		if !opts.HasBaseline {
			switch {
			case hasLocal && hasRemote:
				ls, rs = stAdded, stAdded
			case hasLocal:
				ls, rs = stAdded, stAbsent
			case hasRemote:
				ls, rs = stAbsent, stAdded
			default:
				continue
			}
		} else {
			ls = classify(baseE, hasBase, localE, hasLocal, hasAncestor(p, localDeletedDirs))
			rs = classify(baseE, hasBase, remoteE, hasRemote, hasAncestor(p, remoteDeletedDirs))
		}

		conflict := func(reason string) {
			res.Conflicts = append(res.Conflicts, Conflict{Path: p, Reason: reason})
		}
		upload := func() {
			res.Uploads = append(res.Uploads, Op{Path: p, Entry: localE})
			res.NextEntries[p] = localE
		}
		download := func() {
			res.Downloads = append(res.Downloads, Op{Path: p, Entry: remoteE})
			res.NextEntries[p] = remoteE
		}
		reconcile := func(e inventory.Entry) {
			res.Reconciles = append(res.Reconciles, Op{Path: p, Entry: e})
			res.NextEntries[p] = e
		}
		deleteRemote := func() {
			if opts.NoDelete {
				res.NextEntries[p] = baseE
				return
			}
			res.DeletesRemote = append(res.DeletesRemote, p)
			deleteKinds[p] = baseE.Kind
		}
		deleteLocal := func() {
			if opts.NoDelete {
				res.NextEntries[p] = baseE
				return
			}
			res.DeletesLocal = append(res.DeletesLocal, p)
			deleteKinds[p] = baseE.Kind
		}

		switch {
		case ls == stUnchanged && rs == stUnchanged:
			res.NextEntries[p] = baseE
		case ls == stChanged && rs == stUnchanged, ls == stAdded && rs == stAbsent:
			upload()
		case ls == stUnchanged && rs == stChanged, ls == stAbsent && rs == stAdded:
			download()
		case ls == stChanged && rs == stChanged:
			if inventory.Equal(localE, remoteE) {
				reconcile(localE)
			} else {
				conflict("changed on both sides")
			}
		case ls == stAdded && rs == stAdded:
			if inventory.Equal(localE, remoteE) {
				reconcile(localE)
			} else {
				conflict("added on both sides with different content")
			}
		case ls == stDeleted && rs == stUnchanged:
			deleteRemote()
		case ls == stUnchanged && rs == stDeleted:
			deleteLocal()
		case ls == stDeleted && rs == stDeleted:
			// both sides removed it; drop from baseline regardless of NoDelete
		case ls == stDeleted && (rs == stChanged || rs == stAdded):
			conflict("deleted locally but changed or added remotely")
		case (ls == stChanged || ls == stAdded) && rs == stDeleted:
			conflict("deleted remotely but changed or added locally")
		case ls == stAdded && rs == stGoneByAncestor:
			conflict("added locally but removed remotely with parent directory")
		case ls == stGoneByAncestor && rs == stAdded:
			conflict("added remotely but removed locally with parent directory")
		case ls == stGoneByAncestor && rs == stGoneByAncestor,
			ls == stGoneByAncestor && rs == stAbsent,
			ls == stAbsent && rs == stGoneByAncestor:
			// out of scope on both sides
		default:
			conflict(fmt.Sprintf("unresolvable change (local=%s, remote=%s)", ls, rs))
		}
	}

	// A directory deletion is only valid if no conflict exists below it.
	conflictedDirs := map[string]struct{}{}
	for p, kind := range deleteKinds {
		if kind != inventory.KindDir {
			continue
		}
		for _, c := range res.Conflicts {
			if strings.HasPrefix(c.Path, p+"/") {
				conflictedDirs[p] = struct{}{}
				break
			}
		}
	}
	if len(conflictedDirs) > 0 {
		suppressed := func(p string) bool {
			for d := range conflictedDirs {
				if p == d || strings.HasPrefix(p, d+"/") {
					return true
				}
			}
			return false
		}
		res.DeletesRemote = filterStrings(res.DeletesRemote, suppressed)
		res.DeletesLocal = filterStrings(res.DeletesLocal, suppressed)
	}

	sortOps(res.Uploads)
	sortOps(res.Downloads)
	sortOps(res.Reconciles)
	sortDeletes(res.DeletesRemote)
	sortDeletes(res.DeletesLocal)
	sortConflicts(res.Conflicts)
	return res
}

func filterStrings(in []string, drop func(string) bool) []string {
	out := in[:0]
	for _, s := range in {
		if !drop(s) {
			out = append(out, s)
		}
	}
	return out
}

func sortOps(ops []Op) {
	sort.Slice(ops, func(i, j int) bool { return ops[i].Path < ops[j].Path })
}

func sortDeletes(paths []string) {
	sort.Slice(paths, func(i, j int) bool {
		di, dj := depth(paths[i]), depth(paths[j])
		if di != dj {
			return di > dj
		}
		return paths[i] < paths[j]
	})
}

func sortConflicts(cs []Conflict) {
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].Path != cs[j].Path {
			return cs[i].Path < cs[j].Path
		}
		return cs[i].Reason < cs[j].Reason
	})
}

// TopmostDeletePaths compresses a delete list so that a deleted directory is
// moved as a whole instead of moving each descendant separately.
func TopmostDeletePaths(paths []string) []string {
	sorted := append([]string(nil), paths...)
	sort.Strings(sorted)
	set := make(map[string]struct{}, len(sorted))
	for _, p := range sorted {
		set[p] = struct{}{}
	}
	var out []string
	for _, p := range sorted {
		covered := false
		for i := strings.LastIndexByte(p, '/'); i > 0; i = strings.LastIndexByte(p[:i], '/') {
			if _, ok := set[p[:i]]; ok {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}
