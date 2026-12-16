package cli

import (
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// flags parses "--name value", "--name=value" and boolean "--name" anywhere
// among positional arguments (agents put flags in any order).
type flags struct {
	values map[string][]string
	bools  map[string]bool
	pos    []string
}

// parseFlags parses args. valued lists flags that take a value; boolean lists
// flags that do not. Anything else starting with "-" is an error.
func parseFlags(args []string, valued, boolean []string) (*flags, error) {
	isValued := map[string]bool{}
	for _, g := range spec.GlobalFlags {
		isValued[g.Name] = true
	}
	for _, v := range valued {
		isValued[v] = true
	}
	isBool := map[string]bool{}
	for _, b := range boolean {
		isBool[b] = true
	}
	f := &flags{values: map[string][]string{}, bools: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			f.pos = append(f.pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			f.pos = append(f.pos, arg)
			continue
		}
		name := strings.TrimLeft(arg, "-")
		value, hasValue := "", false
		if k, v, ok := strings.Cut(name, "="); ok {
			name, value, hasValue = k, v, true
		}
		switch {
		case isBool[name]:
			f.bools[name] = !hasValue || value == "true" || value == "1"
		case isValued[name]:
			if !hasValue {
				if i+1 >= len(args) {
					return nil, kernel.Invalid("--%s needs a value", name)
				}
				i++
				value = args[i] //nolint:gosec // i+1 < len(args) was checked above
			}
			f.values[name] = append(f.values[name], value)
		default:
			return nil, kernel.Invalid("unknown flag --%s", name).
				WithFix("run `cadenza help`; put -- before text that starts with -")
		}
	}
	return f, nil
}

// parseCommandFlags parses args with the flags the spec gives the command.
func parseCommandFlags(name string, args []string) (*flags, error) {
	c, ok := spec.LookupCommand(name)
	if !ok {
		panic("cli: unknown command " + name)
	}
	var valued, boolean []string
	for _, fl := range c.Flags {
		if fl.Value {
			valued = append(valued, fl.Name)
		} else {
			boolean = append(boolean, fl.Name)
		}
	}
	return parseFlags(args, valued, boolean)
}

func (f *flags) str(name string) string {
	if v := f.values[name]; len(v) > 0 {
		return v[len(v)-1]
	}
	return ""
}

func (f *flags) all(name string) []string { return f.values[name] }

func (f *flags) bool(name string) bool { return f.bools[name] }
