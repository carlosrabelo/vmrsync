package roots

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Preset is one named root entry in roots.json.
type Preset struct {
	Local  string `json:"local"`
	Remote string `json:"remote,omitempty"`
}

// Selection is a resolved root selector (--root/-r).
type Selection struct {
	Name   string
	Local  string
	Remote string
}

// ConfigPath returns $XDG_CONFIG_HOME/vmrsync/roots.json or ~/.config/vmrsync/roots.json.
func ConfigPath() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "vmrsync", "roots.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "vmrsync", "roots.json"), nil
}

func loadPresets() (map[string]Preset, error) {
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]Preset{}, nil
		}
		return nil, fmt.Errorf("read roots config %s: %w", path, err)
	}
	var presets map[string]Preset
	if err := json.Unmarshal(data, &presets); err != nil {
		return nil, fmt.Errorf("read roots config %s: %w", path, err)
	}
	if presets == nil {
		presets = map[string]Preset{}
	}
	for name, preset := range presets {
		if strings.TrimSpace(preset.Local) == "" {
			return nil, fmt.Errorf("roots config %s: preset %q is missing local", path, name)
		}
	}
	return presets, nil
}

func expandLocal(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", fmt.Errorf("empty local path")
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if p == "~" {
			p = home
		} else {
			p = filepath.Join(home, p[2:])
		}
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func isPathSpec(spec string) bool {
	return spec == "~" || strings.HasPrefix(spec, "~/") ||
		strings.HasPrefix(spec, "/") || strings.HasPrefix(spec, ".") ||
		strings.Contains(spec, "/")
}

func numericLocal(name string) (string, bool) {
	if name == "" {
		return "", false
	}
	for i := 0; i < len(name); i++ {
		if name[i] < '0' || name[i] > '9' {
			return "", false
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	n, err := strconv.Atoi(name)
	if err != nil {
		return "", false
	}
	if n == 0 {
		return filepath.Join(home, "Sources"), true
	}
	return filepath.Join(home, fmt.Sprintf("Sources%d", n)), true
}

// Resolve resolves a --root value: a path-like string, a named preset from
// roots.json, a directory under $HOME, or a numeric alias (0 -> Sources,
// N -> SourcesN).
func Resolve(spec string) (*Selection, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, fmt.Errorf("root selector is empty")
	}
	if isPathSpec(spec) {
		local, err := expandLocal(spec)
		if err != nil {
			return nil, err
		}
		return &Selection{Local: local}, nil
	}

	presets, err := loadPresets()
	if err != nil {
		return nil, err
	}
	if preset, ok := presets[spec]; ok {
		local, err := expandLocal(preset.Local)
		if err != nil {
			return nil, err
		}
		return &Selection{Name: spec, Local: local, Remote: preset.Remote}, nil
	}

	home, err := os.UserHomeDir()
	if err == nil {
		candidate := filepath.Join(home, spec)
		if info, statErr := os.Stat(candidate); statErr == nil && info.IsDir() {
			local, err := expandLocal(candidate)
			if err != nil {
				return nil, err
			}
			return &Selection{Name: spec, Local: local}, nil
		}
	}

	if local, ok := numericLocal(spec); ok {
		abs, err := expandLocal(local)
		if err != nil {
			return nil, err
		}
		return &Selection{Name: spec, Local: abs}, nil
	}
	return nil, fmt.Errorf("root %q not found", spec)
}
