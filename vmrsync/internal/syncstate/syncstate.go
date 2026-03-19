package syncstate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/inventory"
)

const Version = 1

type State struct {
	Version    int                `json:"version"`
	Machine    string             `json:"machine"`
	RemoteRoot string             `json:"remote_root"`
	LocalRoot  string             `json:"local_root"`
	Folder     string             `json:"folder"`
	LastSync   time.Time          `json:"last_sync"`
	Excludes   []string           `json:"excludes,omitempty"`
	Entries    inventory.Snapshot `json:"entries"`
}

func Key(machine, remoteRoot, localRoot, folder string) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s", machine, remoteRoot, localRoot, folder)
	return hex.EncodeToString(h.Sum(nil))
}

func BaseDir() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); xdg != "" {
		return filepath.Join(xdg, "vmrsync"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", "vmrsync"), nil
}

func StateDir() (string, error) {
	base, err := BaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "state"), nil
}

func StatePath(key string) (string, error) {
	dir, err := StateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, key+".json"), nil
}

func TrashDir(key string) (string, error) {
	base, err := BaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "trash", key), nil
}

// Load reads the baseline for key. A missing baseline returns an empty state and false.
func Load(key string) (*State, bool, error) {
	p, err := StatePath(key)
	if err != nil {
		return nil, false, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return &State{Version: Version, Entries: inventory.Snapshot{}}, false, nil
		}
		return nil, false, err
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, false, fmt.Errorf("read baseline %s: %w", p, err)
	}
	if st.Version != Version {
		return nil, false, fmt.Errorf("unsupported baseline version %d in %s", st.Version, p)
	}
	if st.Entries == nil {
		st.Entries = inventory.Snapshot{}
	}
	return &st, true, nil
}

// Save writes the baseline atomically (temp file in the same directory + rename).
func Save(key string, st *State) error {
	dir, err := StateDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if st.Version == 0 {
		st.Version = Version
	}
	if st.Entries == nil {
		st.Entries = inventory.Snapshot{}
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	dest := filepath.Join(dir, key+".json")
	if err := os.Rename(tmpName, dest); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// List returns all baselines known on this machine, sorted for display.
func List() ([]*State, error) {
	dir, err := StateDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	states := make([]*State, 0, len(entries))
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
			continue
		}
		p := filepath.Join(dir, de.Name())
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var st State
		if err := json.Unmarshal(data, &st); err != nil {
			return nil, fmt.Errorf("read baseline %s: %w", p, err)
		}
		if st.Version != Version {
			continue
		}
		if st.Entries == nil {
			st.Entries = inventory.Snapshot{}
		}
		states = append(states, &st)
	}
	sort.Slice(states, func(i, j int) bool {
		if states[i].Machine != states[j].Machine {
			return states[i].Machine < states[j].Machine
		}
		if states[i].LocalRoot != states[j].LocalRoot {
			return states[i].LocalRoot < states[j].LocalRoot
		}
		if states[i].Folder != states[j].Folder {
			return states[i].Folder < states[j].Folder
		}
		return states[i].RemoteRoot < states[j].RemoteRoot
	})
	return states, nil
}
