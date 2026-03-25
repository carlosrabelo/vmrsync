package cli

import (
	"fmt"
	"strings"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/argv"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/config"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/roots"
)

func splitFlag(tok string) (name, value string, hasEq bool) {
	name = strings.TrimLeft(tok, "-")
	if eq := strings.Index(name, "="); eq >= 0 {
		return name[:eq], name[eq+1:], true
	}
	return name, "", false
}

// SplitRootOptions extracts --root/-r selectors from the leading flags,
// returning the selection and the remaining flags for the command parser.
func SplitRootOptions(flags []string) (*roots.Selection, []string, error) {
	var selection *roots.Selection
	var rest []string
	set := func(sel *roots.Selection) error {
		if selection != nil {
			return fmt.Errorf("only one root selector is allowed")
		}
		selection = sel
		return nil
	}

	for i := 0; i < len(flags); i++ {
		tok := flags[i]
		name, value, hasEq := splitFlag(tok)
		if name == "root" || name == "r" {
			spec := value
			if !hasEq {
				if i+1 >= len(flags) || strings.HasPrefix(flags[i+1], "-") {
					return nil, nil, fmt.Errorf("--root requires a value")
				}
				spec = flags[i+1]
				i++
			}
			if strings.TrimSpace(spec) == "" {
				return nil, nil, fmt.Errorf("--root requires a value")
			}
			sel, err := roots.Resolve(spec)
			if err != nil {
				return nil, nil, err
			}
			if err := set(sel); err != nil {
				return nil, nil, err
			}
			continue
		}

		rest = append(rest, tok)
		if !hasEq && argv.ValueFlags[name] && i+1 < len(flags) && !strings.HasPrefix(flags[i+1], "-") {
			i++
			rest = append(rest, flags[i])
		}
	}
	return selection, rest, nil
}

// ApplyRootSelection overrides the local root and optional remote root override.
func ApplyRootSelection(cfg *config.AppConfig, sel *roots.Selection) {
	if sel == nil {
		return
	}
	cfg.LocalRoot = sel.Local
	cfg.RemoteRoot = sel.Remote
}
