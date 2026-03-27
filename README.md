# VM RSync

Bidirectional file synchronization between a local workspace tree and remote machines, driven by rsync over SSH with safe three-way `sync`/`status` commands and raw `restore`/`backup` mirrors.

[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](https://www.gnu.org/licenses/gpl-3.0)
[![Go Version](https://img.shields.io/badge/Go-1.26%2B-blue.svg)](https://go.dev/)
[![Release](https://img.shields.io/github/release/carlosrabelo/vmrsync.svg)](https://github.com/carlosrabelo/vmrsync/releases)

## Highlights

- Safe three-way `vmrsync sync <peer> [<folder>]` with per-machine baselines per peer, supporting both direct machine-to-machine syncs (default) and intermediate staging bridges (`--staging`)
- Abort the entire sync plan on conflicts with zero changes, never delete on first sync, and move overwrites/deletes to local or remote `.vmrsync-trash/`
- Exclude `.git/` and `.vmrsync-trash/` automatically from `sync`, plus `.vmrsyncignore`, `--exclude`, `--exclude-from`, and `--no-delete`
- Inspect known baselines, pending local changes, per-project git summary, and peer 3-way plans without modifying files via `vmrsync status`
- Pull from or push to a remote host with raw mirrors `vmrsync restore` and `vmrsync backup` (not for shared bridges)
- Initialize the staging root `/vmrsync/<basename of local root>` on intermediate hosts with `vmrsync prepare` (uses `sudo` on the remote)
- Switch between local roots with `--root <n|name|path>` (`0` → `~/Sources`, `1` → `~/Sources1`, `2` → `~/Sources2`); optional `~/.config/vmrsync/roots.json` presets
- Default mode mirrors the local absolute path directly on the peer; pass `--staging` to map `~/Sources` → `/vmrsync/Sources`, `~/Sources1` → `/vmrsync/Sources1`, etc. on an intermediate server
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

Install to `~/.local/bin` (default), set `PREFIX` for a custom prefix, or install to `/usr/local/bin` with `make install-system` (`sudo` only if needed). You can also build a `.deb` under `dist/` for manual installation via `dpkg`:

```bash
make install
make uninstall
make install-system     # Install binary to /usr/local/bin (sudo only if needed)
make uninstall-system   # Remove from /usr/local/bin (sudo only if needed)
make package            # Build .deb into dist/ — install manually: sudo dpkg -i dist/*.deb
```

Install system-wide (`/usr/local/bin` via `make install-system`, or `/usr/bin` via manual `.deb` install) before completion so `sudo vmrsync` is on PATH (`secure_path` often omits `~/.local/bin`):

```bash
make build-linux
make install-system            # or: make package && sudo dpkg -i dist/*.deb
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
vmrsync sync other-pc project1           # direct machine-to-machine (default, same local path on the peer)
vmrsync --dry-run sync other-pc project1
vmrsync status                            # baselines, pending local changes, git summary
vmrsync status other-pc project1          # 3-way plan + conflicts, no changes
vmrsync prepare bridge                    # create /vmrsync/Sources on the bridge (--staging, once per root)
vmrsync --root 1 prepare bridge           # create /vmrsync/Sources1
vmrsync --root 1 --staging --dry-run sync bridge project1   # local ~/Sources1 -> /vmrsync/Sources1
vmrsync --staging sync bridge project1    # safe 3-way sync with the bridge (storage only)
vmrsync --root 2 --staging status bridge project1  # 3-way plan + conflicts for ~/Sources2, no changes
vmrsync --staging check bridge project1
vmrsync backup other-pc project1          # raw one-way mirror (do not use with shared bridge)
vmrsync restore other-pc project1
sudo vmrsync completion bash
```

Order is fixed: `vmrsync [options] <command> <machine> [<folder>]`. Options are optional and must precede the command; options after the command or between positionals are rejected. `status` without a machine is the only invocation without a positional argument.

Default sync root is `$HOME/Sources` (`VMRSYNC_PATH`). Direct mode (default) uses the same absolute path on the remote; `--staging` uses `/vmrsync/<basename of local root>` on an intermediate server (e.g. `/vmrsync/Sources`, `/vmrsync/Sources1`). Root selectors (`--root <n|name|path>`, `-r`) override the local root per invocation.

## Configuration

| Variable / flag | Default | Description |
|-----------------|---------|-------------|
| `VMRSYNC_PATH` | `$HOME/Sources` | Local sync root (also used on the remote by default) |
| `--root <n\|name\|path>`, `-r` | — | Select local root; `0` → `~/Sources`, `1` → `~/Sources1`, `2` → `~/Sources2` |
| `XDG_STATE_HOME` | `~/.local/state` | Base for sync baselines (`vmrsync/state/`) and local trash (`vmrsync/trash/`) |
| `XDG_CONFIG_HOME/vmrsync/roots.json` | absent | Optional named presets (`local`, optional `remote` used with `--staging` and `prepare`) |
| `--staging` | off | Use `/vmrsync/<basename>` on an intermediate server instead of mirroring the local path |
| `--timeout-seconds` | `7200` | Hard rsync timeout (`0` disables) |
| `.vmrsyncignore` | — | Auto-loaded exclude patterns in the synced folder |
| `.vmrsync-trash` | reserved | Hidden trash root on the peer; always excluded and rejected as a folder name |

## Project Layout

```
vmrsync/cmd/vmrsync/   # CLI entry point
vmrsync/internal/      # cli, config, roots, hostcheck, rsyncrun, inventory, syncstate, syncplan, remote, syncrun, status, completion, …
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
make install-system    # Install binary to /usr/local/bin
make uninstall-system  # Remove from /usr/local/bin
make package           # Build .deb into dist/ (binary at /usr/bin)
```

## Contributing

1. Fork the repository
2. Create a feature branch: `git checkout -b feat/description`
3. Commit with Conventional Commits: `git commit -m "feat: add X"`
4. Push and open a pull request

Please keep documentation bilingual (English and Portuguese).

## License

This project is licensed under the GNU General Public License v3.0 — see [LICENSE](LICENSE) for details.
