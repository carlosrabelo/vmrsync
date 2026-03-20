package cli

import "github.com/carlosrabelo/vmrsync/vmrsync/internal/argv"

// FindCommand splits an invocation into leading options, command, and remaining
// positionals. Options are only accepted before the command; the command token
// is returned as-is (even if unknown) so callers can report invalid commands.
func FindCommand(args []string) (command string, rest []string, flags []string, err error) {
	positional, flags, err := argv.SplitArgs(args)
	if err != nil {
		return "", nil, nil, err
	}
	if len(positional) == 0 {
		return "", nil, flags, nil
	}
	return positional[0], positional[1:], flags, nil
}
