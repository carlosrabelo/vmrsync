---
layout: default
title: User Guide
---

# VM RSync User Guide

Installation, configuration, usage, and troubleshooting for VM RSync.

## Table of Contents

- [Installation](#installation)
- [Configuration](#configuration)
- [Basic Usage](#basic-usage)
- [Advanced Usage](#advanced-usage)
- [Troubleshooting](#troubleshooting)

## Installation

### Prerequisites

Before installing VM RSync, ensure you have:
- **Go** (version 1.26 or later)
- **rsync** (usually pre-installed on Linux/macOS)
- **SSH client** (usually pre-installed on Linux/macOS)
- For `sync`: a **SHA-256 tool** (`sha256sum` or `shasum`) on the peer (used for remote content hashes)

### Checking Prerequisites

```bash
# Check Go version
go version

# Check rsync availability
rsync --version

# Check SSH availability
ssh -V
```

### Installing VM RSync

1. **Clone the repository**
```bash
git clone https://github.com/carlosrabelo/vmrsync.git
cd vmrsync
```

2. **Build and install**
```bash
make build-linux
make install         # → ~/.local/bin/vmrsync
make install-system  # → /usr/local/bin/vmrsync (sudo only if needed)
make package         # → dist/*.deb (binary at /usr/bin; install manually: sudo dpkg -i dist/*.deb)
```

3. **Install shell completion** (root only, system-wide under `/usr/local`). Install system-wide (`/usr/local/bin` or `.deb`) so `sudo vmrsync` is on PATH (`secure_path` often omits `~/.local/bin`):
```bash
make build-linux && make install-system   # or: make package && sudo dpkg -i dist/*.deb
sudo vmrsync completion bash
sudo vmrsync completion zsh
sudo vmrsync completion fish

# after user-local install:
sudo "$(command -v vmrsync)" completion bash
```

4. **Verify installation**
```bash
vmrsync version
```

### Manual Installation

```bash
make build-linux
install -D target/release/vmrsync $HOME/.local/bin/vmrsync
# or system-wide via .deb:
# make package && sudo dpkg -i dist/*.deb
sudo "$(command -v vmrsync)" completion bash
```

### Uninstallation

```bash
make uninstall         # → ~/.local/bin (sudo only if needed)
make uninstall-system  # → /usr/local/bin (sudo only if needed)
sudo apt remove vmrsync   # or: sudo dpkg -r vmrsync
# Completion (if installed):
sudo rm -f /usr/local/share/bash-completion/completions/vmrsync
sudo rm -f /usr/local/share/zsh/site-functions/_vmrsync
sudo rm -f /usr/local/share/fish/vendor_completions.d/vmrsync.fish
# Legacy user-local completion (older installs):
rm -f ~/.local/share/bash-completion/completions/vmrsync
```

## Configuration

### Environment Variables

**VMRSYNC_PATH** - Local sync root (also used on the remote by default)

```bash
# Set custom sync root
export VMRSYNC_PATH=$HOME/Projects

# Add to shell profile
echo 'export VMRSYNC_PATH=$HOME/Projects' >> ~/.bashrc
source ~/.bashrc
```

Default: `$HOME/Sources`

**XDG_STATE_HOME** - Base directory for per-machine sync baselines and local trash

- Baselines: `$XDG_STATE_HOME/vmrsync/state/<key>.json` (default `~/.local/state/vmrsync/state/`)
- Local trash: `$XDG_STATE_HOME/vmrsync/trash/<key>/<timestamp>/`
- `VMRSYNC_PATH` points at the synced tree; `XDG_STATE_HOME` should stay outside it.

### Root Selection (`--root`)

Switch local roots per invocation; options go before the command:

```bash
vmrsync --root 0 --dry-run sync other-pc project1           # ~/Sources  -> ~/Sources
vmrsync --root 1 --dry-run sync other-pc project1           # ~/Sources1 -> ~/Sources1
vmrsync --root 1 --staging --dry-run sync bridge project1   # ~/Sources1 -> /vmrsync/Sources1
vmrsync --root 2 --staging --dry-run sync bridge project1   # ~/Sources2 -> /vmrsync/Sources2
vmrsync --root Sources1 sync other-pc project1              # $HOME/Sources1
vmrsync --root ~/Outro sync other-pc project1               # arbitrary path
vmrsync -r 1 status                                         # short form
```

- Numeric aliases: `--root 0` → `~/Sources`; `--root 1` → `~/Sources1`; `--root 2` → `~/Sources2`; `--root N` → `~/SourcesN`.
- `--root <n|name|path>` resolves a number (`0`/`1`/`2`…), a path (`~/`, `/`, `.`), a directory under `$HOME`, or a configured preset.
- Optional presets in `$XDG_CONFIG_HOME/vmrsync/roots.json` (default `~/.config/vmrsync/roots.json`) can define custom names and remote overrides for `--staging` and `prepare`:
  ```json
  {
    "work": {"local": "~/Sources1", "remote": "/vmrsync/custom"}
  }
  ```
  Then `vmrsync --root work --staging sync bridge project1`; without `remote`, staging uses `/vmrsync/<basename(local)>`. In direct mode (default), `remote` is ignored and the peer uses the local absolute path.
- Default mode uses the local absolute path on the peer; with `--staging`, the staging root is `/vmrsync/<basename of local root>` (`~/Sources` → `/vmrsync/Sources`).
- Old data under `/vmrsync/<folder>` (legacy layout) is not touched or reused; the first sync to the new root is safe (no deletions). To keep the legacy mapping with `--staging`, set `"remote": "/vmrsync"` in a preset.

### SSH Configuration

#### Using SSH Keys (Recommended)

```bash
# Generate SSH key pair
ssh-keygen -t ed25519 -C "your_email@example.com"

# Copy public key to remote machine
ssh-copy-id user@remote-machine

# Test connection
ssh user@remote-machine
```

#### Custom SSH Port

```bash
# Specify port in command
vmrsync --ssh-port 2222 restore vm21 project1

# Or configure in ~/.ssh/config
Host vm21
    Port 2222
    User your-username
    IdentityFile ~/.ssh/id_rsa
```

#### SSH Config File

Create or edit `~/.ssh/config`:

```
Host vm21
    HostName 192.168.1.100
    User ubuntu
    Port 2222
    IdentityFile ~/.ssh/id_rsa

Host vm22
    HostName 192.168.1.101
    User ubuntu
    Port 22
    IdentityFile ~/.ssh/id_rsa
```

Now use host aliases:
```bash
vmrsync restore vm21 project1
vmrsync backup vm22 project2
```

### Preparing Remote Machines

#### Direct Mode (Default)

No special setup needed. Just ensure your remote user has write access to the directories you want to sync (matching your local absolute path).

#### Staging Mode (`--staging`)

Setup required to use the derived staging root (`/vmrsync/Sources` for `~/Sources`, `/vmrsync/Sources1` for `~/Sources1`) on an intermediate server:

```bash
# Set up intermediate server for the default/selected root (requires sudo on remote)
vmrsync prepare <machine-name>
vmrsync --root 1 prepare <machine-name>

# Examples
vmrsync prepare bridge
vmrsync --root 1 prepare bridge

# Preview without executing
vmrsync --dry-run prepare bridge
```

The prepare command:
- Creates `/vmrsync/<basename of local root>` (or the preset `remote`) on the remote machine
- Sets ownership to match your local UID
- Verifies the directory is ready for syncing

## Basic Usage

### Command Syntax

```
vmrsync [options] <command> <machine> [<folder>]
```

Argument order is fixed: optional options first, then `command`, then `machine`, then optional `folder`. Options after the command or between positionals are rejected. `status` without a machine is the only invocation without a positional argument.

### Commands

| Command      | Description                              |
|--------------|------------------------------------------|
| `restore`    | Sync FROM remote TO local (raw mirror)   |
| `backup`     | Sync FROM local TO remote (raw mirror)   |
| `sync`       | Safe 3-way sync with a peer (baseline, conflict abort, trash) |
| `status`     | Local baselines/git summary; with a machine, the peer plan |
| `check`      | Verify SSH and that sync paths exist     |
| `prepare`    | Create and configure `/vmrsync/<basename>` on remote |
| `completion` | Install system-wide shell completion (root only): bash, zsh, or fish |
| `version`    | Show version                             |
| `help`       | Show help (`-h`, `--help`)               |

### Options

| Option                  | Description                                            |
|-------------------------|--------------------------------------------------------|
| `--root <n\|name\|path>` | Select local root (`--root 0/1/2`, `--root Sources1`, `--root ~/Dir`); `-r` alias |
| `--dry-run`             | Print the rsync command (restore/backup) or preview the sync plan (sync) without running it |
| `--exclude <pattern>`   | Exclude files matching pattern (repeatable)            |
| `--exclude-from <file>` | Read exclude patterns from file                        |
| `--ssh-port <port>`     | SSH port                                               |
| `--ssh-key <path>`      | SSH private key path                                   |
| `--verbose`             | Enable verbose rsync output                            |
| `--quiet`               | Suppress progress output (errors still shown)          |
| `--no-delete`           | Do not delete files at destination / skip deletion propagation in `sync` |
| `--staging`             | Use staging root (`/vmrsync/<basename>`) on an intermediate server instead of mirroring the local path |
| `--timeout-seconds <n>` | Hard cap on rsync runtime in seconds (default `7200`; `0` disables) |
| `-h`, `--help`, `help`  | Show help (exit 0)                                     |

### Examples

```bash
# Sync entire directory tree
vmrsync restore vm21
vmrsync backup vm21

# Sync a specific folder
vmrsync restore vm21 project1
vmrsync backup vm21 project1

# Preview without syncing
vmrsync --dry-run backup vm21 project1

# Exclude files
vmrsync --exclude "*.log" --exclude "node_modules" backup vm21 project1

# Custom SSH options
vmrsync --ssh-port 2222 --ssh-key ~/.ssh/id_rsa restore vm21 project1

# Use staging mode (/vmrsync/<basename> on an intermediate server)
vmrsync --staging backup bridge project1

# Safe multi-machine sync: direct by default, or with a bridge peer using --staging
vmrsync --dry-run sync other-pc project1
vmrsync sync other-pc project1
vmrsync --staging --dry-run sync bridge project1
vmrsync --root 1 --staging --dry-run sync bridge project1
vmrsync --staging sync bridge project1
vmrsync status
vmrsync --staging status bridge project1
```

### Path Structure

**Direct mode (default):**
```
Local:  $VMRSYNC_PATH/[folder]/   →   Remote: $VMRSYNC_PATH/[folder]/
```

**Staging mode (`--staging`):**
```
Local:  $VMRSYNC_PATH/[folder]/   →   Remote: /vmrsync/<basename of $VMRSYNC_PATH>/[folder]/
```
Examples: `~/Sources` → `/vmrsync/Sources`; `--root 1` (`~/Sources1`) → `/vmrsync/Sources1`.

If no folder is specified, the entire root is synced.

#### .vmrsyncignore

Place a `.vmrsyncignore` file in the folder being synced (same format as rsync exclude patterns, one per line). Patterns are loaded automatically on every sync, together with `--exclude-from` and `--exclude`.

```bash
# $VMRSYNC_PATH/project1/.vmrsyncignore
node_modules/
*.log
.git/
```

#### Preflight check

Before your first sync, verify SSH and paths:

```bash
vmrsync check vm21 project1
```

### First Sync

Always test with `--dry-run` first:

```bash
# Test sync from remote to local
vmrsync --dry-run restore vm21 project1

# Test sync from local to remote
vmrsync --dry-run backup vm21 project1

# Perform actual sync
vmrsync restore vm21 project1
```

## Advanced Usage

### Sync Modes

#### Direct Mode (Default)

Replicates your local directory structure directly on the remote machine.

```bash
# Local: /home/user/Sources/project1/
# Remote: /home/user/Sources/project1/

vmrsync backup vm21 project1
```

**Use cases:**
- Direct machine-to-machine synchronization
- Development environments that mirror production
- Working with multiple identical VMs

#### Staging Mode (`--staging`)

Syncs everything to `/vmrsync/<basename of local root>` (e.g. `/vmrsync/Sources`) on an intermediate server.

```bash
# Local: /home/user/Sources/project1/
# Remote: /vmrsync/Sources/project1/

vmrsync --staging backup bridge project1

# With --root 1 (local /home/user/Sources1)
# Remote: /vmrsync/Sources1/project1/
vmrsync --root 1 --staging backup bridge project1
```

**Use cases:**
- Intermediate storage bridge between machines
- Centralized testing environment
- Shared workspace across team members
- Temporary staging before deployment

### Safe Multi-Machine Sync (`sync` and `status`)

`restore` and `backup` are raw one-way mirrors: whichever side runs last wins, and `--delete` removes anything missing on the source. Use **`sync`** when the same folder lives on more than one machine or when a shared storage bridge is involved.

#### How `sync` protects the environment

- **Baseline per machine and peer**: the last synced state is stored locally under `$XDG_STATE_HOME/vmrsync/state/` keyed by peer, remote root, local root, and folder. The bridge holds no state metadata — it is only storage.
- **Three-way plan**: local changes and peer changes since the baseline are computed separately. Only one-sided changes propagate.
- **Conflicts abort everything**: if the same path changed on both sides since the baseline (or one side changed it while the other deleted it), `sync` prints `[CONFLICT] <path>: <reason>` and exits non-zero with **no changes applied** and the old baseline intact.
- **First sync is safe**: with no baseline nothing is deleted; files present only on one side are transferred; files present on both with different content are reported as conflicts (identical ones are reconciled).
- **No `--delete` on transfers**: exact path lists are sent with `--files-from --checksum --delay-updates`; deletions are separate moves to trash.
- **Trash**: overwritten and deleted files are recoverable.
  - Remote: `<remoteRoot>/.vmrsync-trash/<scope>/<UTC timestamp>/` (default `<localRoot>/.vmrsync-trash/project1/...`; with `--staging`, `/vmrsync/Sources/.vmrsync-trash/project1/...`). `.vmrsync-trash` is reserved and always excluded.
  - Local: `$XDG_STATE_HOME/vmrsync/trash/<key>/<timestamp>/`.
- **Baseline commit only after success**: an interrupted or failed sync keeps the previous baseline; the next run reconciles partial state safely.
- **`--no-delete`**: skips propagating deletions and keeps those baseline entries so the next sync proposes them again.
- **`--staging`** works with `sync` when syncing through an intermediate bridge server (under `/vmrsync/<basename>` or preset `remote`).

#### Bridge workflow (work PC, home PC, laptop)

```bash
# once per root/peer
vmrsync prepare bridge
vmrsync --root 1 prepare bridge

# on each machine, before and after work
vmrsync --staging status bridge project1     # review upload/download/delete/conflicts
vmrsync --staging --dry-run sync bridge project1
vmrsync --staging sync bridge project1

# alternative local roots
vmrsync --root 1 --staging --dry-run sync bridge project1
vmrsync --root 2 --staging sync bridge project1

# overall local overview + git state
vmrsync status
vmrsync --root 1 status
```

Each machine keeps its own baseline with the bridge. Changes made on the work PC reach home through the bridge; a machine that has not synced yet will download those changes rather than treat them as local deletions.

Migration note: direct mode is now the default and `--mirror` was removed in favor of `--staging`. Existing baselines remain compatible because each baseline key includes `(machine, remoteRoot, localRoot, folder)`. The old staging layout `/vmrsync/<folder>` (before per-root staging) is neither read nor deleted; to reuse the legacy mapping with `--staging`, define a preset with `"remote": "/vmrsync"`.

#### Direct machine-to-machine workflow

```bash
vmrsync sync other-pc project1
```

The peer only needs `ssh`, `rsync`, and `sha256sum` or `shasum`; it does not need `vmrsync` installed. The same conflict/trash/baseline rules apply, but baselines are kept per peer pair.

#### Git, generated files, and `.vmrsyncignore`

- `sync` always skips `.git/` (git metadata stays with git remotes). Raw `restore`/`backup` still copy it unless excluded in `.vmrsyncignore`.
- Keep generated/build/cache files out of sync with `.vmrsyncignore` (or `--exclude`); ignored paths are out of scope on both sides and never trigger transfers, deletions, or conflicts.
- `vmrsync status` shows a local git summary for project folders directly under `$VMRSYNC_PATH` (branch, changed count, ahead/behind from local refs only, no fetch).

#### Reviewing with `status`

- `vmrsync status` (no peer): local hostname, sync root, every recorded baseline with last sync time and pending local changes since that sync, plus the git summary.
- `vmrsync status <peer> [<folder>]`: runs the read-only scan and prints the 3-way plan and conflicts without changing files, trash, or baseline.
- Losing or deleting the baseline directory is equivalent to a first sync: nothing is deleted, differing overlapping files become conflicts.

#### When to use raw restore/backup

Use `restore`/`backup` only for one-way copies where you control a single source of truth (deploy staging, mirroring a VM). Do not point them with `--delete` at a shared bridge that other machines also write.

### Advanced Filtering

#### Multiple Exclude Patterns

```bash
vmrsync \
  --exclude "*.log" \
  --exclude "*.tmp" \
  --exclude "node_modules/" \
  --exclude ".git/" \
  --exclude "*.pyc" \
  --exclude "__pycache__/" \
  backup vm21 project1
```

#### Language-Specific Excludes

**JavaScript/Node.js:**
```bash
vmrsync \
  --exclude "node_modules/" \
  --exclude "*.log" \
  --exclude ".npm/" \
  --exclude "dist/" \
  --exclude "build/" \
  backup vm21 project1
```

**Python:**
```bash
vmrsync \
  --exclude "__pycache__/" \
  --exclude "*.pyc" \
  --exclude "*.pyo" \
  --exclude ".venv/" \
  --exclude "*.egg-info/" \
  backup vm21 project1
```

**Go:**
```bash
vmrsync \
  --exclude "bin/" \
  --exclude "*.test" \
  --exclude "*.prof" \
  --exclude "vendor/" \
  --exclude ".go/" \
  backup vm21 project1
```

### Performance Optimization

#### Large File Handling

```bash
# Use --no-delete to avoid accidental data loss
vmrsync --no-delete backup vm21 project1

# Preview what will be synced
vmrsync --dry-run --verbose backup vm21 project1

# Sync multiple smaller directories instead of one large one
vmrsync --exclude "assets/" backup vm21 src
vmrsync backup vm21 assets
```

#### Network Optimization

**Slow connections:**
```bash
vmrsync \
  --exclude "*.log" \
  --exclude "*.tmp" \
  --exclude "node_modules/" \
  restore vm21 project1
```

**Fast local network:**
```bash
vmrsync --verbose backup vm21 project1
```

### Automation and Scripts

#### Pre-commit Hook

Create `.git/hooks/pre-commit`:
```bash
#!/bin/bash
BRANCH=$(git rev-parse --abbrev-ref HEAD)

if [ "$BRANCH" = "main" ]; then
    vmrsync --exclude ".git/" --exclude "*.log" backup vm21 .
fi
```

Make executable:
```bash
chmod +x .git/hooks/pre-commit
```

#### Post-commit Hook

Create `.git/hooks/post-commit`:
```bash
#!/bin/bash
vmrsync --exclude ".git/" backup vm21 .
```

#### Cron Jobs

```bash
# Sync every 15 minutes (quiet for cron)
*/15 * * * * $HOME/.local/bin/vmrsync --quiet restore vm21 project1

# Sync every hour with logging
0 * * * * $HOME/.local/bin/vmrsync restore vm21 project1 >> $HOME/vmrsync.log 2>&1

# Sync every morning at 8 AM
0 8 * * * $HOME/.local/bin/vmrsync restore vm21 project1
```

### Multi-Machine Workflows

#### Sync Across Multiple VMs

```bash
#!/bin/bash
MACHINES="vm21 vm22 vm23"
PROJECT="project1"

for machine in $MACHINES; do
    echo "Syncing to $machine..."
    vmrsync --exclude "*.log" backup "$machine" "$PROJECT"
done
```

#### Round-Robin Testing

```bash
#!/bin/bash
MACHINES="vm21 vm22 vm23"
PROJECT="project1"

for machine in $MACHINES; do
    echo "Running tests on $machine..."
    ssh "$machine" "cd ~/Sources/$PROJECT && make test"
done
```

### Backup and Recovery

#### Backup Strategy

```bash
#!/bin/bash
DATE=$(date +%Y%m%d_%H%M%S)
BACKUP_DIR="$HOME/backups/vmrsync/$DATE"

mkdir -p "$BACKUP_DIR"
vmrsync --dry-run restore vm21 . | tee "$BACKUP_DIR/rsync-preview.log"

read -p "Proceed with backup? (y/n) " -n 1 -r
echo
if [[ $REPLY =~ ^[Yy]$ ]]; then
    vmrsync restore vm21 . | tee "$BACKUP_DIR/rsync.log"
    echo "Backup completed: $BACKUP_DIR"
fi
```

### Security Considerations

#### SSH Key Management

```bash
# Development key
vmrsync --ssh-key ~/.ssh/id_dev backup dev-server project1

# Production key
vmrsync --ssh-key ~/.ssh/id_prod backup prod-server project1
```

#### Network Security

`vmrsync` refuses targets that refer to this machine: `localhost` (and common variants), loopback addresses (`127.0.0.1`, `::1`, etc.), the local hostname from `os.Hostname()`, and any address assigned to a non-loopback interface on the host where you run the command. There is no flag to override this. It prevents accidental sync (especially with `--delete`) against your own `~/Sources` or mirror paths.

Use a **real remote hostname or IP** as the machine argument (not `localhost`). If you reach the VM through a bastion, put **`ProxyJump`** or **`ProxyCommand`** in `~/.ssh/config` (or other OpenSSH `Host`/`HostName` settings). `vmrsync` invokes `ssh`/`rsync` like a normal CLI SSH client, so those entries apply automatically when you pass the `Host` alias:

```bash
# ~/.ssh/config example:
# Host my-vm
#   HostName 10.0.0.50
#   User dev
#   ProxyJump user@jump-server

vmrsync backup my-vm project1
```

Direct mode (default) uses the **same absolute path as locally** on the remote machine. For an intermediate staging tree (under `/vmrsync/<basename of local root>` after `vmrsync prepare`), use **`--staging`** — same safety rules apply to the machine you pass.

#### rsync robustness notes

- All SSH invocations use `-o BatchMode=yes` and `-o ConnectTimeout=10` so syncs fail fast instead of prompting for a password.
- SSH connection failures are reported separately from missing remote directories.
- `vmrsync` passes `--protect-args` to rsync to avoid remote-side argument interpretation issues.
- `vmrsync` uses `--mkpath` when available; on older rsync versions it falls back to creating the remote path via SSH for `backup`.
- `--timeout-seconds` sets a hard upper bound on the rsync runtime (default: 7200 seconds; set to 0 to disable).
- `sync` transfers use `--files-from --checksum --delay-updates --backup --backup-dir=<trash>` with no `--delete`; directory entries and empty folders are included; `-rlptz` preserves permissions/times/symlinks without owner/group.

## Troubleshooting

### Installation Issues

#### Binary Not Found

```bash
# Check if binary exists
ls -la $HOME/.local/bin/vmrsync

# Add to PATH if needed
export PATH="$HOME/.local/bin:$PATH"

# Reload shell
source ~/.bashrc
```

#### Build Fails

```bash
# Verify Go installation
go version

# Clean and rebuild
make clean
make build
```

### Connection Problems

#### SSH Connection Refused

```bash
# Test SSH independently
ssh <machine>

# Check if SSH server is running
ssh <machine> "systemctl status ssh"

# Try with custom port
vmrsync --ssh-port 2222 restore <machine> project1
```

#### Authentication Failed

```bash
# Test SSH with verbose output
ssh -v <machine>

# Check SSH key permissions
ls -la ~/.ssh/id_rsa
chmod 600 ~/.ssh/id_rsa

# Copy public key to remote
ssh-copy-id <machine>

# Specify custom key
vmrsync --ssh-key ~/.ssh/custom_key restore <machine> project1
```

#### Connection Timeout

```bash
# Test network connectivity
ping <machine>

# Verify DNS resolution
nslookup <machine>

# Try using IP address
vmrsync restore 192.168.1.100 project1
```

### Synchronization Errors

#### Directory Does Not Exist

```bash
# For direct mode (default), create manually
ssh <machine> "mkdir -p $HOME/Sources/project1"

# For staging mode (--staging), prepare the root selected for this command
vmrsync prepare <machine>
vmrsync --root 1 prepare <machine>

# Verify directory exists
ssh <machine> "ls -la $HOME/Sources/"
```

#### rsync Not Found

```bash
# Install rsync on local
sudo apt-get install rsync  # Ubuntu/Debian
sudo yum install rsync      # CentOS/RHEL

# Install rsync on remote
ssh <machine> "sudo apt-get install rsync"
```

#### Unexpected File Deletions

```bash
# Prefer the safe 3-way sync for shared folders (conflicts abort, deletes go to trash)
vmrsync status <machine> project1
vmrsync --dry-run sync <machine> project1
vmrsync --no-delete sync <machine> project1 # skip deletion propagation

# For raw restore/backup: always test with dry-run first and check direction
vmrsync --dry-run --verbose backup <machine> project1
vmrsync restore <machine> project1  # Remote -> Local
vmrsync backup <machine> project1  # Local -> Remote
```

#### Sync Conflicts (nothing was applied)

```bash
# See the exact plan and conflicting paths
vmrsync status <peer> project1
vmrsync --dry-run sync <peer> project1
# The command prints [CONFLICT] <path>: <reason> and exits non-zero; no files or baseline changed.
# Resolve each path (make both sides equal, or keep the desired side) and rerun:
vmrsync sync <peer> project1
```

Previous versions replaced or deleted by `sync` are in the trash:

- Remote: `<remoteRoot>/.vmrsync-trash/<scope>/<timestamp>/`
- Local: `$XDG_STATE_HOME/vmrsync/trash/<key>/<timestamp>/`

#### Missing Remote Hash Tool (`sync`)

`sync` computes SHA-256 on the peer for changed candidates. If the peer lacks both `sha256sum` and `shasum`, it stops before changing anything:

```bash
ssh <peer> "command -v sha256sum || command -v shasum"
# Debian/Ubuntu peer: sudo apt-get install coreutils
```

#### Reset a Baseline (behaves like a first sync)

Removing the local baseline file makes the next `sync` treat the peer as never synced: nothing is deleted, unique paths transfer, differing overlapping files conflict.

```bash
ls $XDG_STATE_HOME/vmrsync/state/   # default ~/.local/state/vmrsync/state/
vmrsync status                      # shows Peer/Remote/Local/Folder per baseline
```

### Performance Issues

#### Very Slow Sync

```bash
# Check what's being transferred
vmrsync --dry-run --verbose backup <machine> project1

# Exclude unnecessary files
vmrsync \
  --exclude "*.log" \
  --exclude "*.tmp" \
  --exclude "node_modules/" \
  --exclude ".git/" \
  backup <machine> project1

# Sync subdirectories separately
vmrsync backup <machine> project1/src
vmrsync backup <machine> project1/tests
```

#### High CPU Usage

```bash
# Reduce verbosity
vmrsync backup <machine> project1  # without --verbose

# Schedule off-peak
# Add to crontab: 0 2 * * * vmrsync backup <machine> project1

# Exclude more files
vmrsync \
  --exclude "*.log" \
  --exclude "build/" \
  --exclude "dist/" \
  backup <machine> project1
```

### Permission Problems

#### Permission Denied on Remote

```bash
# Check remote directory permissions
ssh <machine> "ls -la $HOME/Sources/project1"

# Fix permissions
ssh <machine> "chown -R $USER:$USER $HOME/Sources/project1"
ssh <machine> "chmod -R u+rw $HOME/Sources/project1"

# For staging mode, run prepare
vmrsync prepare <machine>
```

#### Sudo Required Error

```bash
# Run prepare manually (for --staging)
ssh <machine> "sudo mkdir -p '/vmrsync/Sources' && sudo chown $UID:$(id -g) '/vmrsync/Sources'"

# Or use direct mode (default, no sudo needed)
vmrsync backup <machine> project1
```

### Getting Help

#### Collect Diagnostic Information

```bash
# System information
uname -a
go version
rsync --version
ssh -V

# VM RSync information
vmrsync version

# Network test
ping -c 4 <machine>
ssh -v <machine> "echo 'SSH connection works'"

# Dry run
vmrsync --dry-run --verbose backup <machine> project1

# Environment variables
echo "VMRSYNC_PATH=$VMRSYNC_PATH"
```

#### Enable Logging

```bash
# Redirect output to log file
vmrsync --verbose backup <machine> project1 > vmrsync.log 2>&1
```

### Common Error Messages

| Error | Common Cause | Solution |
|-------|--------------|----------|
| `command not found` | VM RSync not in PATH | Add `$HOME/.local/bin` to PATH |
| `connection refused` | SSH server not running | Start SSH server on remote |
| `permission denied` | SSH key not configured | Setup SSH key authentication |
| `directory does not exist` | Remote directory missing | Create remote dir (default) or run `vmrsync prepare <machine>` (for `--staging`) |
| `rsync: command not found` | rsync not installed | Install rsync on local/remote |
| `sha256sum`/`shasum` not found | peer lacks SHA-256 tool for `sync` | Install `coreutils` on the peer |
| `[CONFLICT] ... no changes applied` | same path changed on both sides | Resolve listed paths and rerun `sync` |
| `timeout` | Network issues | Check network connectivity |

### Best Practices

1. **Always test with --dry-run first**
2. **Use `sync` for multi-machine/bridge folders; keep `restore`/`backup` for one-way mirrors**
3. **Use appropriate exclude patterns and `.vmrsyncignore` for generated files**
4. **Regular backups before major changes**
5. **Monitor sync operations with --verbose**
6. **Keep SSH keys secure (chmod 600)**
7. **Document your sync workflow**
8. **Test disaster recovery procedures**
9. **Keep software updated**

## Additional Resources

- [Main README](../README.md)
- [GitHub Repository](https://github.com/carlosrabelo/vmrsync)
- [rsync documentation](https://linux.die.net/man/1/rsync)
- [SSH documentation](https://www.openssh.com/manual.html)

---

*Last updated: April 2026*
