package usage

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/config"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/version"
)

// Print writes CLI help to stdout.
func Print() {
	cmd := filepath.Base(os.Args[0])
	fmt.Printf(`VM RSync v%s - Synchronize files between local and remote machines via rsync

Usage:
  %s [options] <command> <machine> [<folder>]

Argument order is fixed: optional options first, then command, machine, optional folder.
Options after the command or between positionals are rejected.
status without a machine is the only invocation with no positional arguments.

Commands:
  restore     Sync FROM remote machine TO local machine (raw mirror)
  backup      Sync FROM local machine TO remote machine (raw mirror)
  sync        Safe three-way sync with a peer: conflict abort and trash (direct or --staging)
  status      Show local baselines/git summary; status <machine> [<folder>] shows the sync plan
  check       Verify SSH connectivity and that sync paths exist
  prepare     Create and configure %s/<root> on remote machine (requires sudo)
  completion  Install system-wide shell completion (root only): bash|zsh|fish
  version     Show version information
  help        Show help (-h, --help)

Options:
  --root <n|name|path>   Select local root (0=Sources, 1=Sources1, 2=Sources2; name/path)
  --dry-run              Print the rsync command (restore/backup) or preview the sync plan (sync)
  --exclude <pattern>    Exclude files matching pattern (repeatable)
  --exclude-from <file>  Read exclude patterns from file
  --ssh-port <port>      SSH port
  --ssh-key <path>       SSH private key path
  --verbose              Enable verbose output
  --quiet                Suppress progress output (errors still shown)
  --no-delete            Do not delete files at destination / skip deletion propagation
  --timeout-seconds <n>  Hard timeout for rsync runtime in seconds (0 disables; default: 7200)
  --staging              Use staging root (/vmrsync/<basename>) on an intermediate server instead of mirroring the local path

Environment Variables:
  VMRSYNC_PATH         Local sync root (also remote by default; default: $HOME/Sources)
  XDG_STATE_HOME       Base for sync baselines and local trash (default: ~/.local/state)
  XDG_CONFIG_HOME      Base for optional vmrsync/roots.json presets (default: ~/.config)

Remote root:
  Default (direct): same absolute path as local root
  With --staging:   /vmrsync/<basename of local root> (e.g. ~/Sources -> /vmrsync/Sources, ~/Sources1 -> /vmrsync/Sources1)

Exclude files:
  Patterns from .vmrsyncignore in the synced folder are applied automatically.

Examples:
  %s sync other-pc project1
  %s --dry-run sync other-pc project1
  %s status
  %s status other-pc project1
  %s restore vm21 project1
  %s --exclude "*.log" --exclude "node_modules" backup vm21 project1
  %s --ssh-port 2222 --ssh-key ~/.ssh/id_rsa restore vm21
  %s prepare bridge
  %s --root 1 prepare bridge
  %s --staging check bridge project1
  %s --staging sync bridge project1
  %s --root 1 --staging --dry-run sync bridge project1
  %s --root 2 --staging status bridge project1
`, version.Version, cmd, config.VmrsyncRoot, cmd, cmd, cmd, cmd, cmd, cmd, cmd, cmd, cmd, cmd, cmd, cmd, cmd)
}
