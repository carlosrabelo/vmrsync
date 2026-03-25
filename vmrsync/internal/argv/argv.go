package argv

import (
	"fmt"
	"strings"
)

// ValueFlags lists flags that consume the next argument as their value.
var ValueFlags = map[string]bool{
	"exclude": true, "exclude-from": true, "ssh-port": true, "ssh-key": true, "timeout-seconds": true,
	"root": true, "r": true,
}

// SplitArgs separates leading options from positional arguments. Options must
// come before the first positional; an option after a positional is an error.
func SplitArgs(args []string) (positional []string, flags []string, err error) {
	i := 0
	for i < len(args) && strings.HasPrefix(args[i], "-") {
		arg := args[i]
		name := strings.TrimLeft(arg, "-")
		if eq := strings.Index(name, "="); eq >= 0 {
			name = name[:eq]
		}
		flags = append(flags, arg)
		if ValueFlags[name] && !strings.Contains(arg, "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			i++
			flags = append(flags, args[i])
		}
		i++
	}
	for ; i < len(args); i++ {
		if strings.HasPrefix(args[i], "-") {
			prev := "command"
			if len(positional) > 0 {
				prev = positional[len(positional)-1]
			}
			return nil, nil, fmt.Errorf("options must precede the command; unexpected option %q after %q", args[i], prev)
		}
		positional = append(positional, args[i])
	}
	return positional, flags, nil
}
