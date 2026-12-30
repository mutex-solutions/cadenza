//go:build linux || darwin

package launch

import (
	"os"
	"os/user"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// carried are the variables a program takes from its caller, with what their
// values may look like: words only, never a way to a file of the caller's.
var carried = []struct{ name, value *regexp.Regexp }{
	{regexp.MustCompile(`^(?:LANG|LC_[A-Z]{1,30})$`), regexp.MustCompile(`^[A-Za-z0-9_.@-]{1,64}$`)},
	{regexp.MustCompile(`^TERM$`), regexp.MustCompile(`^[A-Za-z0-9_.+-]{1,64}$`)},
	{regexp.MustCompile(`^TZ$`), regexp.MustCompile(`^:?[A-Za-z0-9_+<>-][A-Za-z0-9_+,.:<>/-]{0,63}$`)},
	{regexp.MustCompile(`^(?:TMPDIR|HOME)$`), regexp.MustCompile(`^/[^\x00-\x1f\x7f]{0,900}$`)},
	{regexp.MustCompile(`^USER$`), regexp.MustCompile(`^[^\x00-\x1f\x7f=/]{1,64}$`)},
}

// Carried is what of a caller's environment reaches a program at all. The
// caller sends no more, and the helper takes no more.
func Carried(env []string) []string {
	var kept []string
	for _, v := range env {
		name, value, _ := strings.Cut(v, "=")
		if utf8.ValidString(v) && !strings.Contains(value, "..") && slices.ContainsFunc(carried, func(c struct{ name, value *regexp.Regexp }) bool {
			return c.name.MatchString(name) && c.value.MatchString(value)
		}) || v == "XDG_RUNTIME_DIR="+runtimeDir() {
			kept = append(kept, v)
		}
	}
	return kept
}

func runtimeDir() string { return "/run/user/" + strconv.Itoa(os.Getuid()) }

// environment is everything the program gets but the keys: a search path of
// the system's folders and its own, whose computer it is, a few words of the
// caller's, and what the card showed. The first of two with one name counts.
func (a Action) environment() []string {
	search := ""
	if len(a.Files) > 0 { // what the person was asked about was found there
		search = a.Files[0].Search
	}
	if search == "" {
		search = SearchPath(a.Plan.Program)
	}
	var all []string
	if a.Mark != "" { // first of all: by it cadenza finds what it started
		all = append(all, MarkName+"="+a.Mark)
	}
	all = append(append(all, a.Plan.Vars...), "PATH="+search)
	if u, err := owner(); err == nil {
		all = append(all, "HOME="+u.HomeDir, "USER="+u.Username)
	}
	taken := map[string]bool{}
	if a.Plan.Method == keywire.Env {
		for _, f := range a.Plan.Fields {
			taken[f.Name] = true
		}
	}
	env := []string{}
	for _, v := range append(all, Carried(a.Env)...) {
		if name, _, _ := strings.Cut(v, "="); !taken[name] {
			taken[name] = true
			env = append(env, v)
		}
	}
	return env
}

// owner is who runs this. Tests are somebody else.
var owner = func() (*user.User, error) { return user.LookupId(strconv.Itoa(os.Getuid())) }

// homeFolder is the home that a program gets, whatever the caller's says.
func homeFolder() string {
	if u, err := owner(); err == nil {
		return u.HomeDir
	}
	home, _ := os.UserHomeDir()
	return home
}

// SearchPath puts the program's own folder last, after the system folders.
func SearchPath(program string) string { _, path := searchPaths(systemDirs(), program); return path }

func systemDirs() []string {
	var dirs []string
	for _, dir := range []string{"/usr/local/sbin", "/usr/local/bin"} {
		if OnlySystem(dir) {
			dirs = append(dirs, dir)
		}
	}
	dirs = append(dirs, "/usr/sbin", "/usr/bin", "/sbin", "/bin")
	return dirs
}

// searchPaths are the folders of the system, and those with the program's own.
func searchPaths(dirs []string, program string) (system, path string) {
	system = strings.Join(dirs, ":")
	own := folderOf(program)
	if !slices.Contains(dirs, own) && !strings.Contains(own, ":") {
		dirs = append(dirs, own)
	}
	return system, strings.Join(dirs, ":")
}

// folderOf is the folder of a program as its path is written: the system
// follows a link in it before a "..".
func folderOf(program string) string {
	if at := strings.LastIndexByte(program, '/'); at > 0 {
		return program[:at]
	}
	return "/"
}
