package adminfacts

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// sudoPrograms are where a system may have sudo, also two of them: the one in
// C and the one in Rust read the same rules differently.
func sudoPrograms() []string {
	var out []string
	for _, dir := range []string{"/usr/bin", "/bin", "/usr/local/bin", "/opt/homebrew/bin", "/usr/lib/cargo/bin", "/run/wrappers/bin"} {
		for _, name := range []string{"sudo", "sudo.ws", "sudo-rs"} {
			out = append(out, filepath.Join(dir, name))
		}
	}
	return out
}

// sudo asks every sudo of the computer what the person may do.
func (j job) sudo(ctx context.Context, who person) keywire.Admin {
	answer := keywire.AdminNo
	var asked []string
	for _, at := range j.sudos {
		program, err := filepath.EvalSymlinks(at)
		if errors.Is(err, fs.ErrNotExist) || err == nil && slices.Contains(asked, program) {
			continue
		}
		asked = append(asked, program)
		answer = keywire.Strongest(answer, j.askSudo(ctx, who, program, err))
	}
	return answer
}

func (j job) askSudo(ctx context.Context, who person, program string, found error) keywire.Admin {
	if found != nil {
		return keywire.AdminUnknown
	}
	about, err := os.Stat(program)
	if err != nil {
		return keywire.AdminUnknown
	}
	if uid, _, known := owner(about); known && (about.Mode()&fs.ModeSetuid == 0 || uid != 0 && uid != j.root) {
		return keywire.AdminNo // it makes nobody root, whatever its name
	}
	if !j.onlyRoots(program) {
		return keywire.AdminUnknown
	}
	s, err := j.run(ctx, program, "-n", "-l", "-U", who.name)
	if err != nil {
		return keywire.AdminUnknown
	}
	return readSudo(who, s)
}

// readSudo reads the answer of `sudo -l -U`: yes for a way without a password,
// no only when every line was understood.
func readSudo(who person, s said) keywire.Admin {
	if strings.Contains(s.out, "NOPASSWD") || strings.Contains(s.out, "!authenticate") {
		return keywire.AdminYes
	}
	if refusedByRust(who, s) {
		return keywire.AdminNo
	}
	if s.exit != 0 || strings.TrimSpace(s.errs) != "" {
		return keywire.AdminUnknown
	}
	if out := strings.TrimSuffix(s.out, "\n"); !strings.Contains(out, "\n") &&
		strings.HasPrefix(out, "User "+who.name+" is not allowed to run sudo on ") {
		return keywire.AdminNo
	}
	defaults, scoped, rules, ok := sudoParts(who, s.out)
	if !ok || len(rules) == 0 {
		return keywire.AdminUnknown
	}
	answer := keywire.Strongest(readDefaults(who, defaults), readScoped(who, scoped))
	for _, rule := range rules {
		if !plainRule(rule) {
			answer = keywire.Strongest(answer, keywire.AdminUnknown)
		}
	}
	return answer
}

// refusedByRust: older versions of the sudo in Rust say in their own way that
// the user may do nothing.
func refusedByRust(who person, s said) bool {
	line := strings.TrimSuffix(s.errs, "\n")
	return s.out == "" && s.exit == 1 && !strings.Contains(line, "\n") &&
		strings.HasPrefix(line, "sudo-rs: Sorry, user root is not allowed to execute 'list' as "+who.name+" on ")
}

// The parts of sudo's answer, in its order. Each may be missing.
const (
	settings = iota + 1
	some     // settings for some commands or some users only
	commands
)

// heading is the part a line begins, or 0.
func heading(who person, line string) int {
	switch {
	case strings.HasPrefix(line, "Matching Defaults entries for "+who.name+" on "):
		return settings
	case line == "Runas and Command-specific defaults for "+who.name+":":
		return some
	case strings.HasPrefix(line, "User "+who.name+" may run the following commands on "):
		return commands
	}
	return 0
}

// sudoParts takes the answer apart. sudo breaks long lines and indents what
// follows. False for a line that belongs to no part, or a part out of order.
func sudoParts(who person, out string) (defaults, scoped string, rules []string, ok bool) {
	const start, more = "    ", "        "
	part := 0
	for line := range strings.Lines(out) {
		line = strings.TrimSuffix(line, "\n")
		switch next := heading(who, line); {
		case line == "":
		case next > part:
			part = next
		case part == settings && strings.HasPrefix(line, start):
			defaults += " " + strings.TrimSpace(line)
		case part == some && strings.HasPrefix(line, start):
			scoped += line
		case part == commands && strings.HasPrefix(line, more) && len(rules) > 0:
			rules[len(rules)-1] += " " + strings.TrimSpace(line)
		case part == commands && strings.HasPrefix(line, start+"("):
			rules = append(rules, strings.TrimSpace(line))
		default:
			return "", "", nil, false
		}
	}
	return defaults, scoped, rules, true
}

// scope is for whom or what the settings after it hold. sudo may write several
// scopes on one line.
var scope = regexp.MustCompile(` {4}Defaults[!>]\S+ `)

// readScoped reads settings that hold for some commands or users as if they
// held for all. A scope of several words isn't told from its settings, so it
// is unknown.
func readScoped(who person, text string) keywire.Admin {
	parts := scope.Split(text, -1)
	answer := keywire.AdminNo
	if parts[0] != "" {
		answer = keywire.AdminUnknown
	}
	for _, one := range parts[1:] {
		answer = keywire.Strongest(answer, readDefaults(who, one))
	}
	return answer
}

// setting is one as sudo prints it: a value with a blank stands in quotes.
var setting = regexp.MustCompile(`^(!?)([a-z_]+)(?:[+-]?=("(?:[^"\\]|\\.)*"|(?:[^\s"\\]|\\.)*))?$`)

// readDefaults looks for the settings that let somebody in without a password.
// One that isn't known to be harmless is unknown.
func readDefaults(who person, text string) keywire.Admin {
	all, ok := splitSettings(text)
	answer := keywire.AdminNo
	if !ok {
		answer = keywire.AdminUnknown
	}
	for _, one := range all {
		m := setting.FindStringSubmatch(one)
		switch {
		case m == nil:
			answer = keywire.Strongest(answer, keywire.AdminUnknown)
		case m[2] == "exempt_group":
			answer = keywire.Strongest(answer, exempt(who, strings.Trim(m[3], `"`)))
		case harmless[m[2]]:
		case m[2] == "timestamp_timeout" && !strings.Contains(m[3], "-"):
		case one == "tty_tickets", one == "timestamp_type=tty", one == "timestamp_type=ppid", one == "!mailerpath":
		default:
			answer = keywire.Strongest(answer, keywire.AdminUnknown)
		}
	}
	return answer
}

var groupName = regexp.MustCompile(`^(#[0-9]+|[A-Za-z0-9_.-]*)$`)

// exempt is yes for a member of the group sudo never asks for a password. sudo
// takes its name in any case, or its number after a #, which it prints as \#.
// id prints a name with a blank as several words, so they are looked for in a row.
func exempt(who person, group string) keywire.Admin {
	group = strings.ReplaceAll(group, `\#`, "#")
	gid, numbered := strings.CutPrefix(group, "#")
	if strings.Contains(strings.ToLower(" "+strings.Join(who.groups, " ")+" "), strings.ToLower(" "+group+" ")) ||
		numbered && who.hasGroup(strings.TrimSpace(gid)) {
		return keywire.AdminYes
	}
	if !groupName.MatchString(group) {
		return keywire.AdminUnknown
	}
	return keywire.AdminNo
}

// splitSettings splits at the commas that stand in no quotes. sudo puts a
// backslash before a quote in quotes, but not before a backslash: \" in front
// of a comma may close the quotes or not, so that isn't ok. Quotes that stay
// open are not a setting's shape.
func splitSettings(text string) ([]string, bool) {
	var all []string
	from, quoted, ok := 0, false, true
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
			if quoted && strings.HasPrefix(text[i:], `",`) {
				ok = false
			}
		case '"':
			quoted = !quoted
		case ',':
			if !quoted {
				all, from = append(all, strings.TrimSpace(text[from:i])), i+1
			}
		}
	}
	if last := strings.TrimSpace(text[from:]); last != "" {
		all = append(all, last)
	}
	return all, ok
}

// harmless are the settings that open no way without a password. A password
// that sudo remembers for everybody, or for ever, is not among them, nor the
// program for mails: sudo may run it as root before it asked for a password.
var harmless = setOf(`env_reset env_keep env_check env_delete env_editor env_file secure_path always_set_home set_home set_logname
	use_pty requiretty visiblepw pwfeedback insults noexec umask umask_override closefrom fqdn editor path_info ignore_dot
	match_group_by_gid always_query_group_plugin preserve_groups
	passprompt passprompt_override badpass_message passwd_tries passwd_timeout rootpw targetpw runaspw
	lecture lecture_file lecture_status_file timestampdir
	log_allowed log_denied log_host log_year log_input log_output log_stdin log_stdout log_stderr log_ttyin log_ttyout logfile loglinelen
	iolog_dir iolog_file iolog_flush iolog_group iolog_mode iolog_user maxseq syslog syslog_badpri syslog_goodpri syslog_maxlen
	mail_always mail_all_cmnds mail_badpass mail_no_host mail_no_perms mail_no_user mailfrom mailsub mailto`)

// knownTags stand in front of a command and don't touch the password; the
// options after them neither.
var (
	knownTags = setOf(`PASSWD: SETENV: NOSETENV: EXEC: NOEXEC: FOLLOW: NOFOLLOW: INTERCEPT: NOINTERCEPT: MAIL: NOMAIL:
		LOG_INPUT: NOLOG_INPUT: LOG_OUTPUT: NOLOG_OUTPUT:`)
	knownOptions = setOf("ROLE TYPE CWD CHROOT TIMEOUT NOTBEFORE NOTAFTER APPARMOR_PROFILE")
	ruleShape    = regexp.MustCompile(`^\([^()]+\) (.+)$`)
	tag          = regexp.MustCompile(`^[A-Z_]+:$`)
	commandStart = regexp.MustCompile(`^(!?ALL,?$|!?/|!?sudoedit$|sha(224|256|384|512):)`)
)

func setOf(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

// plainRule is whether a rule reads "(as whom) TAG: command, …" with nothing
// new in it.
func plainRule(rule string) bool {
	m := ruleShape.FindStringSubmatch(rule)
	if m == nil {
		return false
	}
	command := false
	for _, w := range strings.Fields(m[1]) {
		option, _, _ := strings.Cut(w, "=")
		switch {
		case tag.MatchString(w):
			if !knownTags[w] {
				return false
			}
		case command, option != w && knownOptions[option]:
		case !commandStart.MatchString(w):
			return false
		default:
			command = true
		}
	}
	return command
}
