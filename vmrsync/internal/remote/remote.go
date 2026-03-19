package remote

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"os/exec"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/inventory"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/sshcli"
)

var (
	ExecRsyncOutput = defaultExecRsyncOutput
	ExecSSHStream   = defaultExecSSHStream
)

func RestoreDefaults() {
	ExecRsyncOutput = defaultExecRsyncOutput
	ExecSSHStream = defaultExecSSHStream
}

func defaultExecRsyncOutput(ctx context.Context, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "rsync", args...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		if ctx.Err() != nil {
			return out.Bytes(), fmt.Errorf("rsync list timed out: %w", ctx.Err())
		}
		return out.Bytes(), fmt.Errorf("rsync list failed: %w: %s", err, strings.TrimSpace(errBuf.String()))
	}
	return out.Bytes(), nil
}

func defaultExecSSHStream(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "ssh", args...)
	cmd.Stdin = bytes.NewReader(stdin)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		if ctx.Err() != nil {
			return out.Bytes(), fmt.Errorf("ssh command timed out: %w", ctx.Err())
		}
		return out.Bytes(), &sshcli.CommandError{Output: strings.TrimSpace(errBuf.String()), Err: err}
	}
	return out.Bytes(), nil
}

var listLineRe = regexp.MustCompile(`^(\S{10,})\s+([0-9,]+)\s+(\d{4}/\d{2}/\d{2})\s+(\d{2}:\d{2}:\d{2})\s(.*)$`)

func parseListLine(line string) (rel string, e inventory.Entry, kind byte, link string, ok bool, err error) {
	m := listLineRe.FindStringSubmatch(line)
	if m == nil {
		return "", inventory.Entry{}, 0, "", false, fmt.Errorf("unexpected rsync listing line %q (filenames with newlines are not supported)", line)
	}
	permToken := m[1]
	kind = permToken[0]
	perms := permToken[1:]
	if len(perms) < 9 {
		return "", inventory.Entry{}, 0, "", false, fmt.Errorf("invalid permissions in rsync listing line %q", line)
	}
	perms = perms[:9]

	sizeStr := strings.ReplaceAll(m[2], ",", "")
	size, err := strconv.ParseInt(sizeStr, 10, 64)
	if err != nil {
		return "", inventory.Entry{}, 0, "", false, fmt.Errorf("invalid size in rsync listing line %q", line)
	}
	var mtime int64
	if t, err := time.ParseInLocation("2006/01/02 15:04:05", m[3]+" "+m[4], time.Local); err == nil {
		mtime = t.Unix()
	}

	name := m[5]
	if kind == 'l' {
		idx := strings.Index(name, " -> ")
		if idx < 0 {
			return "", inventory.Entry{}, 0, "", false, fmt.Errorf("symlink listing without target: %q", line)
		}
		link = name[idx+4:]
		name = name[:idx]
	}
	name = strings.TrimPrefix(name, "./")
	if name == "." || name == "" {
		return "", inventory.Entry{}, kind, link, false, nil
	}
	if err := validateRelPath(name); err != nil {
		return "", inventory.Entry{}, 0, "", false, fmt.Errorf("invalid path %q in rsync listing: %w", name, err)
	}

	mode := parseMode(perms)
	switch kind {
	case '-':
		e = inventory.Entry{Kind: inventory.KindFile, Mode: mode, Size: size, MTime: mtime}
	case 'd':
		e = inventory.Entry{Kind: inventory.KindDir, Mode: mode}
	case 'l':
		e = inventory.Entry{Kind: inventory.KindSymlink, Mode: mode, Link: link}
	default:
		return name, inventory.Entry{}, kind, link, false, nil
	}
	return name, e, kind, link, true, nil
}

func parseMode(perms string) uint32 {
	bits := [9]uint32{0400, 0200, 0100, 0040, 0020, 0010, 0004, 0002, 0001}
	var mode uint32
	for i := 0; i < len(perms) && i < 9; i++ {
		switch perms[i] {
		case 'r', 'w', 'x':
			mode |= bits[i]
		case 's', 't':
			mode |= bits[i]
		case 'S', 'T':
			// setuid/setgid/sticky without execute: lower permission bit stays unset
		}
	}
	return mode
}

func validateRelPath(p string) error {
	if p == "" {
		return fmt.Errorf("empty path")
	}
	if strings.HasPrefix(p, "/") {
		return fmt.Errorf("absolute path")
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("unsafe path segment %q", seg)
		}
	}
	return nil
}

func remoteSource(machine, remotePath string) string {
	return fmt.Sprintf("%s:%s/", machine, strings.TrimRight(remotePath, "/"))
}

func sshCommandArgs(sshFlags []string, machine, cmd string) []string {
	args := append([]string{}, sshFlags...)
	args = append(args, machine, cmd)
	return args
}

// List inventories remotePath via rsync --list-only using the same excludes as the sync.
func List(ctx context.Context, machine, remotePath string, sshFlags, excludes []string) (inventory.Snapshot, []string, error) {
	args := []string{"--list-only", "-rlpt", "--protect-args"}
	for _, p := range excludes {
		args = append(args, "--exclude="+p)
	}
	args = append(args, "-e", sshcli.FormatRsyncSSHShell(sshFlags))
	args = append(args, remoteSource(machine, remotePath))

	out, err := ExecRsyncOutput(ctx, args)
	if err != nil {
		return nil, nil, err
	}

	snap := inventory.Snapshot{}
	var warnings []string
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		rel, e, kind, _, ok, err := parseListLine(line)
		if err != nil {
			return nil, nil, err
		}
		if kind != '-' && kind != 'd' && kind != 'l' {
			if rel != "" {
				warnings = append(warnings, "skipping special file: "+rel)
			}
			continue
		}
		if !ok {
			continue
		}
		snap[rel] = e
	}
	return snap, warnings, nil
}

func isSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func buildHashScript(remotePath string, relPaths []string) []byte {
	var b strings.Builder
	b.WriteString("set -e\n")
	b.WriteString("if command -v sha256sum >/dev/null 2>&1; then\n")
	b.WriteString("  htool=sha256sum\n")
	b.WriteString("elif command -v shasum >/dev/null 2>&1; then\n")
	b.WriteString("  htool=shasum\n")
	b.WriteString("else\n")
	b.WriteString("  echo 'vmrsync: neither sha256sum nor shasum found on remote' >&2\n")
	b.WriteString("  exit 127\n")
	b.WriteString("fi\n")
	b.WriteString("cd " + sshcli.ShellQuoteSingle(remotePath) + "\n")
	b.WriteString("hashfile() {\n")
	b.WriteString("  if [ \"$htool\" = sha256sum ]; then sha256sum \"./$1\"; else shasum -a 256 \"./$1\"; fi\n")
	b.WriteString("}\n")
	for _, rel := range relPaths {
		q := sshcli.ShellQuoteSingle(rel)
		fmt.Fprintf(&b, "h=$(hashfile %s)\n", q)
		b.WriteString("h=${h%% *}\n")
		fmt.Fprintf(&b, "printf '%%s\\0%%s\\0' %s \"$h\"\n", q)
	}
	return []byte(b.String())
}

// HashFiles computes SHA-256 hashes for relPaths under remotePath in batched SSH calls.
func HashFiles(ctx context.Context, machine, remotePath string, sshFlags []string, relPaths []string) (map[string]string, error) {
	result := make(map[string]string, len(relPaths))
	if len(relPaths) == 0 {
		return result, nil
	}
	for _, p := range relPaths {
		if err := validateRelPath(p); err != nil {
			return nil, fmt.Errorf("invalid remote hash path %q: %w", p, err)
		}
	}
	const batchSize = 500
	for start := 0; start < len(relPaths); start += batchSize {
		end := start + batchSize
		if end > len(relPaths) {
			end = len(relPaths)
		}
		batch := relPaths[start:end]
		script := buildHashScript(remotePath, batch)
		args := sshCommandArgs(sshFlags, machine, "sh -s")
		out, err := ExecSSHStream(ctx, args, script)
		if err != nil {
			return nil, fmt.Errorf("remote hash failed: %w", err)
		}
		parts := bytes.Split(out, []byte{0})
		if len(parts) > 0 && len(parts[len(parts)-1]) == 0 {
			parts = parts[:len(parts)-1]
		}
		if len(parts)%2 != 0 {
			return nil, fmt.Errorf("remote hash output is malformed")
		}
		batchSeen := make(map[string]string, len(batch))
		for i := 0; i < len(parts); i += 2 {
			p := string(parts[i])
			h := string(parts[i+1])
			if !isSHA256Hex(h) {
				return nil, fmt.Errorf("remote hash for %q is not a valid sha256: %q", p, h)
			}
			batchSeen[p] = h
		}
		for _, p := range batch {
			h, ok := batchSeen[p]
			if !ok {
				return nil, fmt.Errorf("remote hash missing for %q", p)
			}
			result[p] = h
		}
	}
	return result, nil
}

// TrashDelete moves relPaths under remotePath to trashBase on the remote host.
func TrashDelete(ctx context.Context, machine, remotePath, trashBase string, sshFlags []string, relPaths []string) error {
	if len(relPaths) == 0 {
		return nil
	}
	for _, p := range relPaths {
		if err := validateRelPath(p); err != nil {
			return fmt.Errorf("invalid remote delete path %q: %w", p, err)
		}
	}
	var b strings.Builder
	b.WriteString("set -e\n")
	parents := map[string]struct{}{}
	type pair struct{ src, dst string }
	moves := make([]pair, 0, len(relPaths))
	for _, rel := range relPaths {
		src := path.Join(remotePath, rel)
		dst := path.Join(trashBase, rel)
		parents[path.Dir(dst)] = struct{}{}
		moves = append(moves, pair{src: src, dst: dst})
	}
	dirs := make([]string, 0, len(parents))
	for d := range parents {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	for _, d := range dirs {
		fmt.Fprintf(&b, "mkdir -p %s\n", sshcli.ShellQuoteSingle(d))
	}
	for _, mv := range moves {
		fmt.Fprintf(&b, "mv %s %s\n", sshcli.ShellQuoteSingle(mv.src), sshcli.ShellQuoteSingle(mv.dst))
	}
	args := sshCommandArgs(sshFlags, machine, "sh -s")
	if _, err := ExecSSHStream(ctx, args, []byte(b.String())); err != nil {
		return fmt.Errorf("remote delete failed: %w", err)
	}
	return nil
}
