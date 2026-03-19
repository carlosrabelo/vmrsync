package syncrun

import (
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/config"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/remote"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/rsyncrun"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/sshcli"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/syncplan"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/syncstate"
)

func scopeLabel(folder string) string {
	if folder == "" {
		return "root"
	}
	return folder
}

func withTrailingSlash(p string) string {
	return strings.TrimRight(p, "/") + "/"
}

func remoteDirURL(machine, remotePath string) string {
	return fmt.Sprintf("%s:%s", machine, withTrailingSlash(remotePath))
}

func opPaths(ops []syncplan.Op) []string {
	out := make([]string, len(ops))
	for i, op := range ops {
		out[i] = op.Path
	}
	return out
}

func printPlan(cfg *config.AppConfig, insp *Inspection, out io.Writer) {
	if cfg.Quiet && !cfg.DryRun {
		return
	}
	last := "none (first sync)"
	if insp.HadBase && !insp.State.LastSync.IsZero() {
		last = insp.State.LastSync.UTC().Format(time.RFC3339)
	}
	fmt.Fprintf(out, "Sync %s [%s]:\n", cfg.Machine, scopeLabel(insp.Folder))
	fmt.Fprintf(out, "  Local:    %s\n", insp.LocalPath)
	fmt.Fprintf(out, "  Remote:   %s\n", remoteDirURL(cfg.Machine, insp.RemotePath))
	fmt.Fprintf(out, "  Baseline: %s\n", last)
	fmt.Fprintf(out, "  Plan: %d upload(s), %d download(s), %d delete remote, %d delete local, %d reconcile(s)\n",
		len(insp.Plan.Uploads), len(insp.Plan.Downloads),
		len(insp.Plan.DeletesRemote), len(insp.Plan.DeletesLocal),
		len(insp.Plan.Reconciles))

	if cfg.DryRun || cfg.Verbose {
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
	}
}

func printConflicts(insp *Inspection, out io.Writer) {
	for _, c := range insp.Plan.Conflicts {
		fmt.Fprintf(out, "[CONFLICT] %s: %s\n", c.Path, c.Reason)
	}
}

func transferArgs(cfg *config.AppConfig, src, dest, listPath, trashBase string, rsyncExcludes, sshFlags []string) []string {
	args := []string{"-rlptz", "--protect-args"}
	if cfg.Quiet {
		args = append(args, "--info=none")
	} else {
		args = append(args, "--info=progress2")
	}
	if cfg.Verbose {
		args = append(args, "-v")
	}
	args = append(args,
		"--checksum",
		"--delay-updates",
		"--backup",
		"--backup-dir="+trashBase,
		"--files-from="+listPath,
	)
	for _, p := range rsyncExcludes {
		args = append(args, "--exclude="+p)
	}
	args = append(args, "-e", sshcli.FormatRsyncSSHShell(sshFlags))
	args = append(args, src, dest)
	return args
}

func writeFilesFromList(listPath string, paths []string) error {
	var b strings.Builder
	for _, p := range paths {
		if p == "" || strings.ContainsAny(p, "\n") {
			return fmt.Errorf("unsupported path for rsync list: %q", p)
		}
		b.WriteString("./")
		b.WriteString(p)
		b.WriteString("\n")
	}
	return os.WriteFile(listPath, []byte(b.String()), 0600)
}

func apply(cfg *config.AppConfig, insp *Inspection, out io.Writer) error {
	sshFlags := sshcli.BuildSSHFlags(cfg.SSHPort, cfg.SSHKey)

	ts := time.Now().UTC().Format("20060102T150405.000000000Z")
	scope := insp.Folder
	if scope == "" {
		scope = "_root"
	}
	remoteTrash := path.Join(insp.RemoteRoot, ".vmrsync-trash", scope, ts)
	localTrashRoot, err := syncstate.TrashDir(insp.Key)
	if err != nil {
		return err
	}
	localTrash := filepath.Join(localTrashRoot, ts)

	tmpDir, err := os.MkdirTemp("", "vmrsync-sync-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	plan := insp.Plan

	if len(plan.Uploads) > 0 {
		if !insp.RemoteFolderExists {
			mkdirArgs := append(append([]string{}, sshFlags...), cfg.Machine, sshcli.MkdirPCommand(insp.RemotePath))
			if err := rsyncrun.ExecSSH(mkdirArgs); err != nil {
				return sshFailure(cfg.Machine, err)
			}
		}
		listPath := filepath.Join(tmpDir, "upload.list")
		if err := writeFilesFromList(listPath, opPaths(plan.Uploads)); err != nil {
			return err
		}
		args := transferArgs(cfg,
			withTrailingSlash(insp.LocalPath),
			remoteDirURL(cfg.Machine, insp.RemotePath),
			listPath,
			remoteTrash,
			insp.RsyncExcludes,
			sshFlags,
		)
		err := withTimeout(cfg, func(ctx context.Context) error {
			return rsyncrun.ExecRsync(ctx, args)
		})
		if err != nil {
			return fmt.Errorf("[ERROR] upload failed: %w", err)
		}
	}

	if len(plan.Downloads) > 0 {
		if !insp.LocalFolderExists {
			if err := os.MkdirAll(insp.LocalPath, 0755); err != nil {
				return fmt.Errorf("[ERROR] failed to create local path %s: %w", insp.LocalPath, err)
			}
		}
		listPath := filepath.Join(tmpDir, "download.list")
		if err := writeFilesFromList(listPath, opPaths(plan.Downloads)); err != nil {
			return err
		}
		args := transferArgs(cfg,
			remoteDirURL(cfg.Machine, insp.RemotePath),
			withTrailingSlash(insp.LocalPath),
			listPath,
			localTrash,
			insp.RsyncExcludes,
			sshFlags,
		)
		err := withTimeout(cfg, func(ctx context.Context) error {
			return rsyncrun.ExecRsync(ctx, args)
		})
		if err != nil {
			return fmt.Errorf("[ERROR] download failed: %w", err)
		}
	}

	deletesLocal := syncplan.TopmostDeletePaths(plan.DeletesLocal)
	for _, rel := range deletesLocal {
		src := filepath.Join(insp.LocalPath, filepath.FromSlash(rel))
		dst := filepath.Join(localTrash, filepath.FromSlash(rel))
		if err := moveToTrash(src, dst); err != nil {
			return fmt.Errorf("[ERROR] local delete failed for %s: %w", rel, err)
		}
	}

	deletesRemote := syncplan.TopmostDeletePaths(plan.DeletesRemote)
	if len(deletesRemote) > 0 {
		err := withTimeout(cfg, func(ctx context.Context) error {
			return remote.TrashDelete(ctx, cfg.Machine, insp.RemotePath, remoteTrash, sshFlags, deletesRemote)
		})
		if err != nil {
			return fmt.Errorf("[ERROR] %w", err)
		}
	}

	newState := &syncstate.State{
		Version:    syncstate.Version,
		Machine:    cfg.Machine,
		RemoteRoot: insp.RemoteRoot,
		LocalRoot:  insp.LocalRoot,
		Folder:     insp.Folder,
		LastSync:   time.Now().UTC(),
		Excludes:   append([]string(nil), insp.Excludes...),
		Entries:    insp.Plan.NextEntries,
	}
	if err := syncstate.Save(insp.Key, newState); err != nil {
		return fmt.Errorf("[ERROR] failed to save baseline: %w", err)
	}

	usedTrash := len(plan.DeletesLocal)+len(plan.DeletesRemote) > 0
	if !usedTrash {
		for _, op := range plan.Uploads {
			if _, ok := insp.Remote[op.Path]; ok {
				usedTrash = true
				break
			}
		}
	}
	if !usedTrash {
		for _, op := range plan.Downloads {
			if _, ok := insp.Local[op.Path]; ok {
				usedTrash = true
				break
			}
		}
	}

	if !cfg.Quiet {
		fmt.Fprintf(out, "[INFO] Sync complete: %d upload(s), %d download(s), %d delete(s)\n",
			len(plan.Uploads), len(plan.Downloads), len(plan.DeletesLocal)+len(plan.DeletesRemote))
		if usedTrash {
			fmt.Fprintf(out, "  Trash (remote): %s\n", remoteTrash)
			fmt.Fprintf(out, "  Trash (local):  %s\n", localTrash)
		}
	}
	return nil
}

// Run inspects, plans, and (unless dry-run) applies a symmetric 3-way sync.
func Run(cfg *config.AppConfig, out io.Writer) error {
	insp, err := Inspect(cfg)
	if err != nil {
		return err
	}

	for _, w := range insp.Warnings {
		fmt.Fprintf(out, "[WARN] %s\n", w)
	}

	if len(insp.Plan.Conflicts) > 0 {
		printConflicts(insp, out)
		return fmt.Errorf("sync aborted: %d conflict(s); no changes applied", len(insp.Plan.Conflicts))
	}

	printPlan(cfg, insp, out)

	if cfg.DryRun {
		return nil
	}
	return apply(cfg, insp, out)
}
