package syncrun

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/config"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/excludes"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/inventory"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/remote"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/rsyncrun"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/sshcli"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/syncplan"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/syncstate"
)

const ReservedTrashPattern = "/.vmrsync-trash/"

// DefaultGitPattern is always excluded from safe sync; git metadata is managed
// by git remotes, not by file sync.
const DefaultGitPattern = ".git/"

// Inspection is the read-only result of scanning local and remote trees and
// computing a 3-way plan. It never mutates local, remote, or baseline state.
type Inspection struct {
	Key     string
	State   *syncstate.State
	HadBase bool

	LocalRoot  string
	LocalPath  string
	RemoteRoot string
	RemotePath string
	Folder     string

	RemoteFolderExists bool
	LocalFolderExists  bool

	Excludes      []string // selected CLI/state excludes
	RsyncExcludes []string // excludes passed to rsync (includes reserved trash)

	Local  inventory.Snapshot
	Remote inventory.Snapshot

	Plan     syncplan.Result
	Warnings []string
}

func localPathFor(root, folder string) string {
	if folder == "" {
		return root
	}
	return filepath.Join(root, filepath.FromSlash(folder))
}

func remotePathFor(root, folder string) string {
	if folder == "" {
		return root
	}
	return path.Join(root, folder)
}

func withTimeout(cfg *config.AppConfig, fn func(context.Context) error) error {
	ctx := context.Background()
	if cfg.TimeoutSeconds > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(cfg.TimeoutSeconds)*time.Second)
		defer cancel()
	}
	return fn(ctx)
}

func sshFailure(machine string, err error) error {
	if strings.Contains(err.Error(), "timed out") {
		return fmt.Errorf("[ERROR] SSH connection to %s timed out. Verify network reachability and ~/.ssh/config.", machine)
	}
	return fmt.Errorf("[ERROR] SSH connection to %s failed: %v\n[HINT] Verify key auth and run: ssh -o BatchMode=yes %s", machine, err, machine)
}

func testRemoteDir(cfg *config.AppConfig, sshFlags []string, dir string) (bool, error) {
	args := append(append([]string{}, sshFlags...), cfg.Machine, sshcli.TestDirCommand(dir))
	err := rsyncrun.ExecSSHCheck(args)
	if err == nil {
		return true, nil
	}
	if code, ok := sshcli.ExitCode(err); ok && code == 1 {
		return false, nil
	}
	return false, sshFailure(cfg.Machine, err)
}

func validateFolder(folder string) error {
	if folder == "" {
		return nil
	}
	for _, seg := range strings.Split(folder, "/") {
		if seg == ".vmrsync-trash" {
			return fmt.Errorf("security error: folder must not use reserved name .vmrsync-trash")
		}
	}
	return nil
}

// Inspect gathers local/remote snapshots and the 3-way plan.
func Inspect(cfg *config.AppConfig) (*Inspection, error) {
	folder := cfg.Folder
	if err := validateFolder(folder); err != nil {
		return nil, err
	}
	localRoot := cfg.LocalRoot
	remoteRoot := cfg.EffectiveRemoteRoot()
	localPath := localPathFor(localRoot, folder)
	remotePath := remotePathFor(remoteRoot, folder)

	rootInfo, err := os.Stat(localRoot)
	if err != nil {
		return nil, fmt.Errorf("[ERROR] local root does not exist: %s", localRoot)
	}
	if !rootInfo.IsDir() {
		return nil, fmt.Errorf("[ERROR] local root is not a directory: %s", localRoot)
	}

	sshFlags := sshcli.BuildSSHFlags(cfg.SSHPort, cfg.SSHKey)
	rootExists, err := testRemoteDir(cfg, sshFlags, remoteRoot)
	if err != nil {
		return nil, err
	}
	if !rootExists {
		if cfg.Staging {
			return nil, fmt.Errorf("[ERROR] directory %s does not exist on %s. Run: vmrsync prepare %s", remoteRoot, cfg.Machine, cfg.Machine)
		}
		return nil, fmt.Errorf("[ERROR] directory %s does not exist on %s", remoteRoot, cfg.Machine)
	}

	key := syncstate.Key(cfg.Machine, remoteRoot, localRoot, folder)
	st, hadBase, err := syncstate.Load(key)
	if err != nil {
		return nil, fmt.Errorf("[ERROR] %w", err)
	}

	cliExcludes := append([]string(nil), cfg.Excludes...)
	if cfg.ExcludeFrom == "" && len(cliExcludes) == 0 && hadBase && len(st.Excludes) > 0 {
		cliExcludes = append([]string(nil), st.Excludes...)
	}

	ignorePatterns, err := excludes.LoadFile(filepath.Join(localPath, ".vmrsyncignore"))
	if err != nil {
		return nil, fmt.Errorf("[ERROR] failed to read .vmrsyncignore: %w", err)
	}
	matcherPatterns := append([]string(nil), ignorePatterns...)
	matcherPatterns = append(matcherPatterns, cliExcludes...)
	matcherPatterns = append(matcherPatterns, ReservedTrashPattern, DefaultGitPattern)
	matcher := inventory.NewMatcher(matcherPatterns)

	rsyncExcludes := append([]string(nil), ignorePatterns...)
	rsyncExcludes = append(rsyncExcludes, cliExcludes...)
	rsyncExcludes = append(rsyncExcludes, ReservedTrashPattern, DefaultGitPattern)

	insp := &Inspection{
		Key:           key,
		State:         st,
		HadBase:       hadBase,
		LocalRoot:     localRoot,
		LocalPath:     localPath,
		RemoteRoot:    remoteRoot,
		RemotePath:    remotePath,
		Folder:        folder,
		Excludes:      cliExcludes,
		RsyncExcludes: rsyncExcludes,
		Local:         inventory.Snapshot{},
		Remote:        inventory.Snapshot{},
	}

	if info, statErr := os.Stat(localPath); statErr == nil {
		if !info.IsDir() {
			return nil, fmt.Errorf("[ERROR] local path is not a directory: %s", localPath)
		}
		insp.LocalFolderExists = true
		snap, warnings, err := inventory.ScanLocal(localPath, matcher, st.Entries)
		if err != nil {
			return nil, fmt.Errorf("[ERROR] local scan failed: %w", err)
		}
		insp.Local = snap
		insp.Warnings = append(insp.Warnings, warnings...)
	} else if !os.IsNotExist(statErr) {
		return nil, fmt.Errorf("[ERROR] local path %s: %w", localPath, statErr)
	}

	exists, err := testRemoteDir(cfg, sshFlags, remotePath)
	if err != nil {
		return nil, err
	}
	insp.RemoteFolderExists = exists
	if exists {
		var remoteSnap inventory.Snapshot
		var warnings []string
		err := withTimeout(cfg, func(ctx context.Context) error {
			var lerr error
			remoteSnap, warnings, lerr = remote.List(ctx, cfg.Machine, remotePath, sshFlags, rsyncExcludes)
			return lerr
		})
		if err != nil {
			return nil, fmt.Errorf("[ERROR] remote scan failed: %w", err)
		}
		insp.Remote = remoteSnap
		insp.Warnings = append(insp.Warnings, warnings...)

		var candidates []string
		for p, e := range insp.Remote {
			if e.Kind != inventory.KindFile {
				continue
			}
			if be, ok := st.Entries[p]; ok && inventory.QuickMatch(be, e) {
				e.Hash = be.Hash
				insp.Remote[p] = e
				continue
			}
			candidates = append(candidates, p)
		}
		if len(candidates) > 0 {
			var hashes map[string]string
			err := withTimeout(cfg, func(ctx context.Context) error {
				var herr error
				hashes, herr = remote.HashFiles(ctx, cfg.Machine, remotePath, sshFlags, candidates)
				return herr
			})
			if err != nil {
				return nil, fmt.Errorf("[ERROR] remote hash failed: %w", err)
			}
			for _, p := range candidates {
				e := insp.Remote[p]
				e.Hash = hashes[p]
				if e.Hash == "" {
					return nil, fmt.Errorf("[ERROR] remote hash missing for %s", p)
				}
				insp.Remote[p] = e
			}
		}
	}

	insp.Plan = syncplan.Build(st.Entries, insp.Local, insp.Remote, syncplan.Options{
		HasBaseline: hadBase,
		NoDelete:    cfg.NoDelete,
	})
	return insp, nil
}
