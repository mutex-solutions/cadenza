package adminfacts

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// doas reads the rules of doas, a smaller sudo that some systems have.
func (j job) doas(who person) keywire.Admin {
	answer := keywire.AdminNo
	for _, pattern := range j.doasFiles {
		files, err := filepath.Glob(pattern)
		if err != nil {
			return keywire.AdminUnknown
		}
		for _, file := range files {
			answer = keywire.Strongest(answer, doasFile(who, file))
		}
	}
	return answer
}

func doasFile(who person, file string) keywire.Admin {
	about, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return keywire.AdminNo
	}
	if err != nil || !about.Mode().IsRegular() || about.Size() > maxSaid {
		return keywire.AdminUnknown
	}
	body, err := os.ReadFile(file)
	if err != nil {
		return keywire.AdminUnknown
	}
	return readDoas(who, string(body))
}

// readDoas is yes when a rule lets the person in without a password, also if
// a later one takes it back; no only when every line was understood.
func readDoas(who person, text string) keywire.Admin {
	answer := keywire.AdminNo
	for line := range strings.Lines(text) {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		answer = keywire.Strongest(answer, doasRule(who, line))
	}
	return answer
}

func doasRule(who person, line string) keywire.Admin {
	if strings.ContainsAny(line, `"\`) {
		return keywire.AdminUnknown // quotes and broken lines aren't read
	}
	line, _, _ = strings.Cut(line, "#")
	words := strings.Fields(strings.NewReplacer("{", " { ", "}", " } ").Replace(line))
	if len(words) == 0 || words[0] == "deny" {
		return keywire.AdminNo
	}
	if words[0] != "permit" {
		return keywire.AdminUnknown
	}
	free, words, ok := doasOptions(words[1:])
	if !ok || len(words) == 0 || len(words) > 1 && words[1] != "as" && words[1] != "cmd" {
		return keywire.AdminUnknown
	}
	if free && who.is(words[0]) {
		return keywire.AdminYes
	}
	return keywire.AdminNo
}

// doasOptions reads the options in front of the name; free is without a
// password.
func doasOptions(words []string) (free bool, rest []string, ok bool) {
	for len(words) > 0 {
		switch words[0] {
		case "nopass":
			free = true
		case "nolog", "persist", "keepenv":
		case "setenv":
			end := slices.Index(words, "}")
			if end < 0 || words[1] != "{" {
				return free, nil, false
			}
			words = words[end:]
		default:
			return free, words, true
		}
		words = words[1:]
	}
	return free, nil, false
}

// is reports whether a rule's name means the person: a user, or a group after
// a colon, each by name or number.
func (p person) is(name string) bool {
	if group, ok := strings.CutPrefix(name, ":"); ok {
		return slices.Contains(p.groups, group) || p.hasGroup(group)
	}
	return name == p.name || isNumber(name, p.uid)
}

func (p person) hasGroup(text string) bool {
	return slices.ContainsFunc(p.gids, func(gid uint32) bool { return isNumber(text, gid) })
}

// isNumber compares as numbers: sudo and doas also take 0100 and +100 for 100.
func isNumber(text string, id uint32) bool {
	n, err := strconv.ParseInt(text, 10, 64)
	return err == nil && n == int64(id)
}

func number(id uint32) string { return strconv.FormatUint(uint64(id), 10) }
