package cli

import (
	"maps"
	"slices"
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

// parseFlags parses the args of command. valued lists flags that take a value; boolean lists
// flags that do not. Anything else starting with "-" is an error.
func parseFlags(command string, args []string, valued, boolean []string) (*flags, error) {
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
		if !strings.HasPrefix(arg, "-") || arg == "-" || isHelpToken(arg) {
			// Help was already handled when it was a flag; after a positional
			// argument it is literal text (for example a reply saying "-h").
			f.pos = append(f.pos, arg)
			continue
		}
		name, value, hasValue := splitFlag(arg)
		switch {
		case isBool[name]:
			on, err := switchValue(name, value, hasValue)
			if err != nil {
				return nil, err
			}
			f.bools[name] = on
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
			fix := "run `cadenza " + command + " --help` for its flags; put -- before text that starts with -"
			if near := kernel.Nearest(name, append(slices.Sorted(maps.Keys(isValued)), slices.Sorted(maps.Keys(isBool))...)); near != "" {
				fix = "did you mean --" + near + "? " + fix
			}
			return nil, kernel.Invalid("unknown flag --%s", name).WithFix("%s", fix)
		}
	}
	return f, nil
}

// switchValue is whether a boolean flag is on: alone, or with a yes/no value.
func switchValue(name, value string, hasValue bool) (bool, error) {
	switch {
	case !hasValue || value == "true" || value == "1":
		return true, nil
	case value == "false" || value == "0":
		return false, nil
	}
	return false, kernel.Invalid("--%s is a switch, got %q", name, value).WithFix("pass --%s alone, or leave it out", name)
}

func isHelpToken(arg string) bool { return arg == "-h" || arg == "--help" }

// splitFlag splits "--name=value" or "--name" into its name and value.
func splitFlag(arg string) (name, value string, hasValue bool) {
	name = strings.TrimLeft(arg, "-")
	if k, v, ok := strings.Cut(name, "="); ok {
		return k, v, true
	}
	return name, "", false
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
	return parseFlags(name, args, valued, boolean)
}

// noArgs refuses positional arguments to a command that takes none, with the
// wording logout uses: a stray word may have meant something the command would
// have done more narrowly, and ignoring it silently would lose it.
func noArgs(f *flags, name string) error {
	if len(f.pos) == 0 {
		return nil
	}
	return kernel.Invalid("%s takes no arguments, got %q", name, f.pos[0]).
		WithFix("run `cadenza %s` alone", name)
}

func (f *flags) str(name string) string {
	if v := f.values[name]; len(v) > 0 {
		return v[len(v)-1]
	}
	return ""
}

func (f *flags) all(name string) []string { return f.values[name] }

func (f *flags) bool(name string) bool { return f.bools[name] }
