# VM RSync

Bidirectional file synchronization between a local workspace tree and remote machines, driven by rsync over SSH with safe three-way `sync`/`status` commands and raw `restore`/`backup` mirrors.

[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](https://www.gnu.org/licenses/gpl-3.0)
[![Go Version](https://img.shields.io/badge/Go-1.26%2B-blue.svg)](https://go.dev/)
[![Release](https://img.shields.io/github/release/carlosrabelo/vmrsync.svg)](https://github.com/carlosrabelo/vmrsync/releases)

## Highlights

- Safe three-way `vmrsync sync <peer> [<folder>]` with per-machine baselines per peer, supporting both storage bridges and direct machine-to-machine syncs
- Abort the entire sync plan on conflicts with zero changes, never delete on first sync, and move overwrites/deletes to local or remote `.vmrsync-trash/`
- Exclude `.git/` and `.vmrsync-trash/` automatically from `sync`, plus `.vmrsyncignore`, `--exclude`, `--exclude-from`, and `--no-delete`
- Inspect known baselines, pending local changes, per-project git summary, and peer 3-way plans without modifying files via `vmrsync status`
- Pull from or push to a remote host with raw mirrors `vmrsync restore` and `vmrsync backup` (not for shared bridges)
- Initialize `/vmrsync` on remote hosts with `vmrsync prepare` (uses `sudo` on the remote)
- Sync to `/vmrsync` on the remote by default, or use `--mirror` to match the local path
- Reject targets resolving to the local machine (localhost, loopback, local hostname, local IPs), including `host:port` forms
- Preview with `--dry-run`, cap runtime with `--timeout-seconds`, tune SSH with `--ssh-port` / `--ssh-key`, and verify connectivity with `vmrsync check`
- Install system-wide shell completion via `sudo vmrsync completion bash|zsh|fish`

## Prerequisites

- **Go 1.26+** — build from source; [download](https://go.dev/dl/)
- **rsync** and **OpenSSH client** (`ssh`) on the machine where you run `vmrsync`
- **SHA-256 tool** (`sha256sum` or `shasum`) on the peers you `sync` with (used for remote content hashes; `sync` fails clearly if missing)
- **SSH access** to the remote host (and `sudo` on the remote for `prepare`)
- **Root** — required for system-wide `completion` under `/usr/local`

## Installation

### Build from Source

```bash
git clone https://github.com/carlosrabelo/vmrsync.git
cd vmrsync
make build-linux
```

Install to `~/.local/bin` (default), or set `PREFIX` for a custom prefix. System-wide install is via a `.deb`:

```bash
make install
make uninstall
make package
make install-system
make uninstall-system
```

Prefer the `.deb` (binary at `/usr/bin`) before completion so `sudo vmrsync` is on PATH (`secure_path` often omits `~/.local/bin`):

```bash
make build-linux
make package
make install-system
sudo vmrsync completion bash   # or zsh / fish

# after user-local install:
sudo "$(command -v vmrsync)" completion bash
```

See the [User Guide](docs/GUIDE.md) for completion cleanup paths (system-wide and legacy user-local).

### Using `go install`

```bash
go install github.com/carlosrabelo/vmrsync/vmrsync/cmd/vmrsync@latest
```

## Usage

Full guides (also on [GitHub Pages](https://carlosrabelo.github.io/vmrsync/)): [User Guide](docs/GUIDE.md) · [Guia de Uso](docs/GUIDE-PT.md)

```bash
vmrsync prepare bridge               # create /vmrsync on the peer (staging, once per peer)
vmrsync --dry-run sync bridge project1
vmrsync sync bridge project1         # safe 3-way sync with the bridge (storage only)
vmrsync status                       # baselines, pending local changes, git summary
vmrsync status bridge project1       # 3-way plan + conflicts, no changes
vmrsync --mirror sync other-pc project1 # direct machine-to-machine (same local path on the peer)
vmrsync check bridge project1
vmrsync backup bridge project1       # raw one-way mirror (do not use with shared bridge)
vmrsync restore bridge project1
sudo vmrsync completion bash
```

Order is fixed: `vmrsync [options] <command> <machine> [<folder>]`. Options are optional and must precede the command; options after the command or between positionals are rejected. `status` without a machine is the only invocation without a positional argument.

Default sync root is `$HOME/Sources` (`VMRSYNC_PATH`). Staging (default) uses `/vmrsync` on the remote; `--mirror` uses the same path on the remote.

## Configuration

| Variable / flag | Default | Description |
|-----------------|---------|-------------|
| `VMRSYNC_PATH` | `$HOME/Sources` | Local sync root (also remote with `--mirror`) |
| `XDG_STATE_HOME` | `~/.local/state` | Base for sync baselines (`vmrsync/state/`) and local trash (`vmrsync/trash/`) |
| `--mirror` | off | Mirror the local path on the remote instead of `/vmrsync` |
| `--timeout-seconds` | `7200` | Hard rsync timeout (`0` disables) |
| `.vmrsyncignore` | — | Auto-loaded exclude patterns in the synced folder |
| `.vmrsync-trash` | reserved | Hidden trash root on the peer; always excluded and rejected as a folder name |

## Project Layout

```
vmrsync/cmd/vmrsync/   # CLI entry point
vmrsync/internal/      # cli, config, hostcheck, rsyncrun, inventory, syncstate, syncplan, remote, syncrun, status, completion, …
target/                  # Build output: target/debug/, target/release/ (git-ignored)
.make/                 # Build and install scripts
docs/                  # User guides + GitHub Pages
```

## Development

```bash
make build             # Debug build into target/debug/vmrsync
make build-linux       # Release build into target/release/vmrsync
make test              # Run all tests
make quality           # Format, vet, and test
make install           # Install binary to ~/.local/bin
make uninstall         # Remove from ~/.local/bin
make package           # Build .deb into dist/ (binary at /usr/bin)
make install-system    # Install the .deb system-wide (dpkg)
make uninstall-system  # Remove the system-wide package
```

## Contributing

1. Fork the repository
2. Create a feature branch: `git checkout -b feat/description`
3. Commit with Conventional Commits: `git commit -m "feat: add X"`
4. Push and open a pull request

Please keep documentation bilingual (English and Portuguese).

## License

This project is licensed under the GNU General Public License v3.0 — see [LICENSE](LICENSE) for details.
