package status

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/config"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/excludes"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/inventory"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/syncrun"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/syncstate"
)

func defaultExecGit(dir string, args ...string) ([]byte, error) {
	full := append([]string{"--no-optional-locks", "-C", dir}, args...)
	return exec.Command("git", full...).CombinedOutput()
}

var ExecGit = defaultExecGit

func RestoreGitDefault() {
	ExecGit = defaultExecGit
}

func Run(cfg *config.AppConfig, out io.Writer) error {
	if cfg.Machine == "" {
		return localOverview(cfg, out)
	}
	return peerStatus(cfg, out)
}

func localOverview(cfg *config.AppConfig, out io.Writer) error {
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "unknown"
	}
	fmt.Fprintf(out, "Local machine: %s\n", hostname)
	fmt.Fprintf(out, "Local root:    %s\n", cfg.LocalRoot)

	states, err := syncstate.List()
	if err != nil {
		return fmt.Errorf("[ERROR] failed to list baselines: %w", err)
	}
	if len(states) == 0 {
		fmt.Fprintln(out, "Sync baselines: none")
	} else {
		fmt.Fprintln(out, "Sync baselines:")
		for _, st := range states {
			last := "never"
			if !st.LastSync.IsZero() {
				last = st.LastSync.UTC().Format(time.RFC3339)
			}
			scope := st.Folder
			if scope == "" {
				scope = "root"
			}
			fmt.Fprintf(out, "  Peer: %s  Remote: %s  Local: %s  Folder: %s  Last sync: %s\n",
				st.Machine, st.RemoteRoot, st.LocalRoot, scope, last)
			if len(st.Excludes) > 0 {
				fmt.Fprintf(out, "    Excludes: %s\n", strings.Join(st.Excludes, ", "))
			}
			pending := localPending(st.LocalRoot, st.Folder, st.Excludes, st.Entries)
			fmt.Fprintf(out, "    Pending local changes since last sync: %d\n", pending)
		}
	}

	printGitSummary(cfg.LocalRoot, out)
	return nil
}

func localPending(localRoot, folder string, cliExcludes []string, base inventory.Snapshot) int {
	localPath := localRoot
	if folder != "" {
		localPath = filepath.Join(localRoot, filepath.FromSlash(folder))
	}
	ignorePatterns, err := excludes.LoadFile(filepath.Join(localPath, ".vmrsyncignore"))
	if err != nil {
		return 0
	}
	patterns := append([]string(nil), ignorePatterns...)
	patterns = append(patterns, cliExcludes...)
	patterns = append(patterns, syncrun.ReservedTrashPattern, syncrun.DefaultGitPattern)
	matcher := inventory.NewMatcher(patterns)

	var cur inventory.Snapshot
	if info, err := os.Stat(localPath); err == nil && info.IsDir() {
		snap, _, err := inventory.ScanLocal(localPath, matcher, base)
		if err != nil {
			return 0
		}
		cur = snap
	} else {
		cur = inventory.Snapshot{}
	}
	filteredBase := inventory.Snapshot{}
	for p, e := range base {
		if matcher.Match(p, e.Kind == inventory.KindDir) {
			continue
		}
		filteredBase[p] = e
	}
	return countDiff(filteredBase, cur)
}

func countDiff(base, cur inventory.Snapshot) int {
	seen := map[string]struct{}{}
	for p := range base {
		seen[p] = struct{}{}
	}
	for p := range cur {
		seen[p] = struct{}{}
	}
	n := 0
	for p := range seen {
		be, okB := base[p]
		ce, okC := cur[p]
		if !okB || !okC || !inventory.Equal(be, ce) {
			n++
		}
	}
	return n
}

func gitRepoExists(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}

func printGitSummary(root string, out io.Writer) {
	var repos []string
	if gitRepoExists(root) {
		repos = append(repos, root)
	}
	if entries, err := os.ReadDir(root); err == nil {
		for _, de := range entries {
			if !de.IsDir() || strings.HasPrefix(de.Name(), ".") {
				continue
			}
			dir := filepath.Join(root, de.Name())
			if gitRepoExists(dir) {
				repos = append(repos, dir)
			}
		}
	}
	if len(repos) == 0 {
		fmt.Fprintln(out, "Git repositories: none")
		return
	}
	fmt.Fprintln(out, "Git repositories:")
	for _, repo := range repos {
		name := filepath.Base(repo)
		if repo == root {
			name = "."
		}
		fmt.Fprintf(out, "  %s: %s\n", name, gitSummary(repo))
	}
}

var aheadRe = regexp.MustCompile(`ahead (\d+)`)
var behindRe = regexp.MustCompile(`behind (\d+)`)

func gitSummary(repo string) string {
	out, err := ExecGit(repo, "status", "--porcelain=v1", "--branch")
	if err != nil {
		if strings.Contains(err.Error(), "executable file not found") || strings.Contains(err.Error(), "not found") {
			return "git not available"
		}
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "git status failed (" + msg + ")"
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	var branch string
	var ahead, behind string
	hasTracking := false
	dirty := 0
	for i, line := range lines {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			rest := strings.TrimPrefix(line, "## ")
			if idx := strings.Index(rest, " ["); idx >= 0 {
				meta := rest[idx+2:]
				rest = rest[:idx]
				if m := aheadRe.FindStringSubmatch(meta); m != nil {
					ahead = m[1]
				}
				if m := behindRe.FindStringSubmatch(meta); m != nil {
					behind = m[1]
				}
			}
			if idx := strings.Index(rest, "..."); idx >= 0 {
				hasTracking = true
				rest = rest[:idx]
			}
			branch = strings.TrimSpace(rest)
			continue
		}
		if i > 0 {
			dirty++
		}
	}
	if branch == "" {
		branch = "unknown"
	}
	parts := []string{"branch " + branch, fmt.Sprintf("%d changed", dirty)}
	if hasTracking {
		if ahead == "" {
			ahead = "0"
		}
		if behind == "" {
			behind = "0"
		}
		parts = append(parts, "ahead "+ahead, "behind "+behind)
	}
	return strings.Join(parts, ", ")
}

func peerStatus(cfg *config.AppConfig, out io.Writer) error {
	insp, err := syncrun.Inspect(cfg)
	if err != nil {
		return err
	}
	for _, w := range insp.Warnings {
		fmt.Fprintf(out, "[WARN] %s\n", w)
	}

	last := "none (first sync)"
	if insp.HadBase && !insp.State.LastSync.IsZero() {
		last = insp.State.LastSync.UTC().Format(time.RFC3339)
	}
	scope := insp.Folder
	if scope == "" {
		scope = "root"
	}
	fmt.Fprintf(out, "Status %s [%s]:\n", cfg.Machine, scope)
	fmt.Fprintf(out, "  Local:    %s\n", insp.LocalPath)
	fmt.Fprintf(out, "  Remote:   %s:%s\n", cfg.Machine, insp.RemotePath)
	fmt.Fprintf(out, "  Baseline: %s\n", last)
	if len(insp.Excludes) > 0 {
		fmt.Fprintf(out, "  Excludes: %s\n", strings.Join(insp.Excludes, ", "))
	}
	fmt.Fprintf(out, "  Plan: %d upload(s), %d download(s), %d delete remote, %d delete local, %d reconcile(s)\n",
		len(insp.Plan.Uploads), len(insp.Plan.Downloads),
		len(insp.Plan.DeletesRemote), len(insp.Plan.DeletesLocal),
		len(insp.Plan.Reconciles))
	if !insp.HadBase {
		fmt.Fprintln(out, "  Note: no baseline yet; the first sync will not delete anything.")
	}

	for _, op := range insp.Plan.Uploads {
		fmt.Fprintf(out, "[UPLOAD] %s\n", op.Path)
	}
	for _, op := range insp.Plan.Downloads {
		fmt.Fprintf(out, "[DOWNLOAD] %s\n", op.Path)
	}
	for _, p := range insp.Plan.DeletesRemote {
		fmt.Fprintf(out, "[DELETE REMOTE] %s\n", p)
	}
	for _, p := range insp.Plan.DeletesLocal {
		fmt.Fprintf(out, "[DELETE LOCAL] %s\n", p)
	}
	for _, c := range insp.Plan.Conflicts {
		fmt.Fprintf(out, "[CONFLICT] %s: %s\n", c.Path, c.Reason)
	}
	return nil
}
