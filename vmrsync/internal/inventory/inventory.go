package inventory

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Kind string

const (
	KindFile    Kind = "file"
	KindDir     Kind = "dir"
	KindSymlink Kind = "symlink"
)

// Entry describes one path in a synced tree. MTime is used only as a quick-check
// cache for file hashes; equality ignores it.
type Entry struct {
	Kind  Kind   `json:"kind"`
	Mode  uint32 `json:"mode"`
	Size  int64  `json:"size,omitempty"`
	MTime int64  `json:"mtime,omitempty"`
	Hash  string `json:"hash,omitempty"`
	Link  string `json:"link,omitempty"`
}

type Snapshot map[string]Entry

func Equal(a, b Entry) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case KindDir:
		return a.Mode == b.Mode
	case KindSymlink:
		return a.Link == b.Link
	case KindFile:
		if a.Mode != b.Mode {
			return false
		}
		if a.Hash == "" || b.Hash == "" {
			return a.Hash == b.Hash && a.Size == b.Size
		}
		return a.Hash == b.Hash
	default:
		return false
	}
}

// QuickMatch reports whether cur has the same cheap metadata as base, allowing
// reuse of base.Hash without re-reading the file.
func QuickMatch(base, cur Entry) bool {
	if base.Kind != KindFile || cur.Kind != KindFile {
		return false
	}
	return base.Hash != "" &&
		base.Size == cur.Size &&
		base.MTime == cur.MTime &&
		base.Mode == cur.Mode
}

type rule struct {
	re          *regexp.Regexp
	dirOnly     bool
	pathPattern bool
}

type Matcher struct {
	rules []rule
}

// NewMatcher builds a matcher for rsync-style exclude patterns (the subset used
// by .vmrsyncignore: basename or path globs, *, ?, [...], **, trailing / for dirs).
func NewMatcher(patterns []string) *Matcher {
	m := &Matcher{}
	for _, raw := range patterns {
		if raw == "" {
			continue
		}
		dirOnly := strings.HasSuffix(raw, "/")
		p := strings.TrimSuffix(raw, "/")
		if p == "" {
			continue
		}
		pathPattern := strings.Contains(p, "/")
		if strings.HasPrefix(p, "/") {
			p = strings.TrimPrefix(p, "/")
			pathPattern = true
		}
		glob := globToRegex(p)
		var expr string
		if dirOnly {
			expr = "^" + glob + "$"
		} else if pathPattern {
			expr = "^" + glob + `(?:/.*)?$`
		} else {
			expr = `(?:^|.*/)` + glob + `(?:/.*)?$`
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			re = regexp.MustCompile(regexp.QuoteMeta(raw))
		}
		m.rules = append(m.rules, rule{re: re, dirOnly: dirOnly, pathPattern: pathPattern})
	}
	return m
}

func globToRegex(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch c {
		case '*':
			if i+1 < len(p) && p[i+1] == '*' {
				i++
				if i+1 < len(p) && p[i+1] == '/' {
					i++
					b.WriteString(`(?:.*/)?`)
				} else {
					b.WriteString(`.*`)
				}
				continue
			}
			b.WriteString(`[^/]*`)
		case '?':
			b.WriteString(`[^/]`)
		case '[':
			end := i + 1
			if end < len(p) && (p[end] == '!' || p[end] == '^') {
				end++
			}
			if end < len(p) && p[end] == ']' {
				end++
			}
			for end < len(p) && p[end] != ']' {
				end++
			}
			if end >= len(p) {
				b.WriteString(`\[`)
				continue
			}
			class := p[i+1 : end]
			if strings.HasPrefix(class, "!") {
				class = "^" + class[1:]
			}
			b.WriteString("[")
			b.WriteString(class)
			b.WriteString("]")
			i = end
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return b.String()
}

func (m *Matcher) Match(rel string, isDir bool) bool {
	if m == nil {
		return false
	}
	for _, r := range m.rules {
		if r.dirOnly {
			parts := strings.Split(rel, "/")
			for n := 1; n <= len(parts); n++ {
				if n == len(parts) && !isDir {
					break
				}
				target := parts[n-1]
				if r.pathPattern {
					target = strings.Join(parts[:n], "/")
				}
				if r.re.MatchString(target) {
					return true
				}
			}
			continue
		}
		if r.re.MatchString(rel) {
			return true
		}
	}
	return false
}

func permBits(mode fs.FileMode) uint32 {
	return uint32(mode.Perm())
}

func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ScanLocal walks root and builds a snapshot. Ignored paths and their subtrees
// are skipped. Special files are skipped with warnings. File hashes are reused
// from base when cheap metadata matches.
func ScanLocal(root string, m *Matcher, base Snapshot) (Snapshot, []string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		return nil, nil, fmt.Errorf("not a directory: %s", root)
	}

	snap := Snapshot{}
	var warnings []string

	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == root {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.ContainsAny(rel, "\n") {
			return fmt.Errorf("filename with newline is not supported: %q", rel)
		}

		isDir := d.IsDir()
		if m.Match(rel, isDir) {
			if isDir {
				return filepath.SkipDir
			}
			return nil
		}

		fi, err := d.Info()
		if err != nil {
			return err
		}
		mode := fi.Mode()

		if isDir {
			snap[rel] = Entry{Kind: KindDir, Mode: permBits(mode)}
			return nil
		}
		if mode&fs.ModeSymlink != 0 {
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			snap[rel] = Entry{Kind: KindSymlink, Mode: permBits(mode), Link: target}
			return nil
		}
		if !mode.IsRegular() {
			warnings = append(warnings, fmt.Sprintf("skipping special file: %s", rel))
			return nil
		}

		e := Entry{
			Kind:  KindFile,
			Mode:  permBits(mode),
			Size:  fi.Size(),
			MTime: fi.ModTime().Unix(),
		}
		if be, ok := base[rel]; ok && QuickMatch(be, e) {
			e.Hash = be.Hash
		} else {
			h, err := HashFile(p)
			if err != nil {
				return err
			}
			e.Hash = h
		}
		snap[rel] = e
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return snap, warnings, nil
}
