package config

import (
	"path"
	"path/filepath"
	"strings"
)

// VmrsyncRoot is the remote staging parent directory.
const VmrsyncRoot = "/vmrsync"

// AppConfig stores the configuration for a sync operation.
type AppConfig struct {
	Command     string
	Machine     string
	Folder      string
	DryRun      bool
	Excludes    []string
	SSHPort     string
	SSHKey      string
	Verbose     bool
	NoDelete    bool
	Quiet       bool
	ExcludeFrom string
	// TimeoutSeconds is a hard upper bound for the rsync process runtime.
	// 0 disables the timeout.
	TimeoutSeconds int
	LocalRoot      string
	// RemoteRoot overrides the derived staging root when non-empty.
	RemoteRoot string
	Mirror     bool // when true, remote uses the local path instead of staging
}

// StagingRoot returns /vmrsync/<basename of localRoot>.
func StagingRoot(localRoot string) string {
	clean := filepath.Clean(strings.TrimSpace(localRoot))
	if clean == "" || clean == "." || clean == string(filepath.Separator) {
		return VmrsyncRoot
	}
	base := filepath.Base(clean)
	if base == "" || base == "." || base == ".." || base == string(filepath.Separator) {
		return VmrsyncRoot
	}
	return path.Join(VmrsyncRoot, base)
}

// EffectiveRemoteRoot returns the remote root to use:
// --mirror → the local root exactly; explicit override → that path;
// default staging → /vmrsync/<basename(localRoot)>.
func (c *AppConfig) EffectiveRemoteRoot() string {
	if c.Mirror {
		return c.LocalRoot
	}
	if c.RemoteRoot != "" {
		return c.RemoteRoot
	}
	return StagingRoot(c.LocalRoot)
}

// ExcludeFlags is a flag.Value that supports multiple --exclude flags.
type ExcludeFlags []string

func (i *ExcludeFlags) String() string {
	return strings.Join(*i, " ")
}

func (i *ExcludeFlags) Set(value string) error {
	*i = append(*i, value)
	return nil
}
