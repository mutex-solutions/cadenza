package adminfacts

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	no      = keywire.AdminNo
	unknown = keywire.AdminUnknown
	yes     = keywire.AdminYes
)

var dana = person{name: "dana", uid: 4242, gids: []uint32{4242, 4300}, groups: []string{"dana", "trusted", "domain", "users", `dom\staff`}}

// What sudo 1.9.16 and 1.9.17 and sudo-rs 0.2.5 and 0.2.8 really answer.
const (
	defaults = `Matching Defaults entries for dana on box:
    env_reset, mail_badpass,
    secure_path=/usr/local/sbin\:/usr/local/bin\:/usr/sbin\:/usr/bin\:/sbin\:/bin,
    use_pty`
	may     = "\n\nUser dana may run the following commands on box:\n"
	scoped  = "\n\nRunas and Command-specific defaults for dana:\n" // after defaults
	withAll = defaults + may + "    (ALL : ALL) ALL\n"
)

func TestSudoAnswers(t *testing.T) {
	rust := "User dana may run the following commands on box:\n"
	for name, c := range map[string]struct {
		said said
		want keywire.Admin
	}{
		"with a password":              {said{out: withAll}, no},
		"with a password, rust":        {said{out: rust + "    (ALL : ALL) ALL\n"}, no},
		"not allowed":                  {said{out: "User dana is not allowed to run sudo on box.\n"}, no},
		"not allowed, older rust":      {said{errs: "sudo-rs: Sorry, user root is not allowed to execute 'list' as dana on box.\n", exit: 1}, no},
		"older rust adds something":    {said{errs: "sudo-rs: Sorry, user root is not allowed to execute 'list' as dana on box.\nbut\n", exit: 1}, unknown},
		"another user is not allowed":  {said{out: "User eve is not allowed to run sudo on box.\n"}, unknown},
		"another is not, older rust":   {said{errs: "sudo-rs: Sorry, user root is not allowed to execute 'list' as eve on box.\n", exit: 1}, unknown},
		"more after not allowed":       {said{out: "User dana is not allowed to run sudo on box.\nbut\n"}, unknown},
		"older rust complains too":     {said{errs: "/etc/sudoers:1:1: what\nsudo-rs: Sorry, user root is not allowed to execute 'list' as dana on box.\n", exit: 1}, unknown},
		"no password":                  {said{out: defaults + may + "    (ALL) NOPASSWD: ALL\n"}, yes},
		"no password, rust":            {said{out: rust + "    (ALL) NOPASSWD: ALL\n"}, yes},
		"no password, and a complaint": {said{out: rust + "    (ALL) NOPASSWD: ALL\n", errs: "what\n", exit: 1}, yes},
		"no password for one command": {said{out: defaults + may + "    (root) /usr/bin/ls -l *, NOPASSWD: /usr/bin/id, SETENV: PASSWD:\n" +
			"        /usr/bin/env, sudoedit /etc/hosts\n"}, yes},
		"a setting asks nobody":         {said{out: defaults + ", !authenticate" + may + "    (ALL) ALL\n"}, yes},
		"a setting asks nobody, scoped": {said{out: defaults + "\n\nRunas and Command-specific defaults for dana:\n    Defaults>root !authenticate    Defaults!/usr/bin/id !authenticate" + may + "    (ALL) ALL\n"}, yes},
		"another scoped setting":        {said{out: defaults + "\n\nRunas and Command-specific defaults for dana:\n    Defaults!/usr/bin/id noexec" + may + "    (ALL) ALL\n"}, no},
		"an unknown scoped setting":     {said{out: defaults + scoped + "    Defaults!/usr/bin/id pam_service=mine" + may + "    (ALL) ALL\n"}, unknown},
		"scoped, nothing else":          {said{out: scoped[len("\n\n"):] + "    Defaults>root !lecture" + may + "    (ALL) ALL\n"}, no},
		"two scopes on a line":          {said{out: defaults + scoped + "    Defaults>root !lecture    Defaults!/usr/bin/id noexec, umask=022" + may + "    (ALL) ALL\n"}, no},
		"two scopes, the first unknown": {said{out: defaults + scoped + "    Defaults>root pam_service=mine    Defaults!/usr/bin/id noexec" + may + "    (ALL) ALL\n"}, unknown},
		"two scopes, the last unknown":  {said{out: defaults + scoped + "    Defaults>root !lecture    Defaults!/usr/bin/id noexec, new_thing" + may + "    (ALL) ALL\n"}, unknown},
		"a scoped exempt group":         {said{out: defaults + scoped + "    Defaults!/usr/bin/id exempt_group=trusted" + may + "    (ALL) ALL\n"}, yes},
		"a scoped long line":            {said{out: defaults + scoped + "    Defaults!/usr/bin/id env_keep+=\"A B\n    C\", noexec" + may + "    (ALL) ALL\n"}, no},
		"a scope of several words":      {said{out: defaults + scoped + "    Defaults!/usr/bin/id -u, /bin/ls noexec" + may + "    (ALL) ALL\n"}, unknown},
		"a scope that looks harmless":   {said{out: defaults + scoped + "    Defaults!/usr/bin/a mailto=b pam_service=mine" + may + "    (ALL) ALL\n"}, unknown},
		"scoped without a scope":        {said{out: defaults + scoped + "    noexec" + may + "    (ALL) ALL\n"}, unknown},
		"scoped for somebody else":      {said{out: defaults + strings.Replace(scoped, "dana", "eve", 1) + "    Defaults>root noexec" + may + "    (ALL) ALL\n"}, unknown},
		"scoped after the rules":        {said{out: withAll + "\nRunas and Command-specific defaults for dana:\n    Defaults>root noexec\n"}, unknown},
		"in the exempt group":           {said{out: defaults + ", exempt_group=trusted" + may + "    (ALL) ALL\n"}, yes},
		"not in the exempt group":       {said{out: defaults + ", exempt_group=others" + may + "    (ALL) ALL\n"}, no},
		"rust doesn't know a setting":   {said{out: rust + "    (ALL) ALL\n", errs: "/etc/sudoers.d/t:1:10: unknown setting: 'exempt_group'\n"}, unknown},
		"a broken rule":                 {said{out: withAll, errs: "/etc/sudoers.d/t:2:9: syntax error\n"}, unknown},
		"it failed":                     {said{out: withAll, exit: 1}, unknown},
		"it said nothing":               {said{}, unknown},
		"nothing but settings":          {said{out: defaults + "\n"}, unknown},
		"no rule":                       {said{out: strings.TrimSuffix(defaults+may, "\n") + "\n"}, unknown},
		"a line of its own":             {said{out: withAll + "something new\n"}, unknown},
		"settings twice":                {said{out: withAll + defaults + "\n"}, unknown},
		"the first line twice":          {said{out: withAll + "Matching Defaults entries for dana on box:\n"}, unknown},
		"rules without whom":            {said{out: defaults + may + "    ALL\n"}, unknown},
		"a rule with something new":     {said{out: defaults + may + "    (ALL) ALL\n    (ALL) NEWTAG: ALL\n"}, unknown},
		"another user's settings":       {said{out: strings.Replace(withAll, "dana", "eve", 1)}, unknown},
		"another user's rules":          {said{out: strings.Replace(withAll, "User dana", "User eve", 1)}, unknown},
		"about another user":            {said{out: strings.ReplaceAll(withAll, "dana", "eve")}, unknown},
		"long lines and quotes": {said{out: defaults + `, passprompt="a, b (x) %%u: ", timestamp_timeout=5, env_keep+="A B
    C", !lecture` + may + `    (ALL) CWD=/tmp TIMEOUT=300 /usr/bin/a,
        /usr/bin/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbb,
        sha224:0GomF8mNN3wlDt1HD9XldjJ3SNgpFdbjO1+NsQ== /bin/ls, !/usr/bin/su
`}, no},
	} {
		if got := readSudo(dana, c.said); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

func TestSudoSettings(t *testing.T) {
	for text, want := range map[string]keywire.Admin{
		"":                              no,
		"env_reset":                     no,
		`secure_path=/a\:/b, use_pty`:   no,
		`passprompt="x, new_thing"`:     no,
		`passprompt=a\,b`:               no,
		`passprompt="a \"b\" c"`:        no,
		"passprompt=a pam_service=mine": unknown, // sudo puts a blank in quotes, so these are two
		`exempt_group="trusted"`:        yes,
		"exempt_group=Trusted":          yes, // sudo doesn't look at the case
		`exempt_group=\#4300`:           yes, // sudo puts a backslash before the #
		`exempt_group=\#4301`:           no,
		"exempt_group=4300":             no,  // without a # it is a name
		`exempt_group=\#04300`:          yes, // sudo reads a number, not a text
		`exempt_group=\#+4300`:          yes,
		`exempt_group="# 4300"`:         yes,
		`exempt_group=\#-4300`:          unknown,
		`exempt_group=dom\staff`:        yes, // the backslash belongs to the name
		`exempt_group="Domain Users"`:   yes, // id prints a name with a blank as two words
		`exempt_group="domain"`:         yes, // may be one of the two: the safe side
		`exempt_group="main users"`:     unknown,
		`exempt_group="other users"`:    unknown,
		"exempt_group=others":           no,
		"!exempt_group":                 no,
		`passprompt="a \", exempt_group=trusted, mailto=", mailto=x\"`: unknown, // sudo doesn't escape a backslash at the end
		`passprompt=a\", use_pty`:                                      no,      // outside quotes it is one of the value
		`passprompt="a \"`:                                             unknown,
		"mailerpath=/home/dana/m":                                      unknown, // sudo may run it as root, without a password
		"mailerflags=-C/home/dana/m":                                   unknown,
		"!mailerpath":                                                  no,
		"timestamp_timeout=15":                                         no,
		"timestamp_timeout=-1":                                         unknown, // remembers for ever
		"timestamp_type=tty":                                           no,
		"timestamp_type=global":                                        unknown, // remembers for every program
		"tty_tickets":                                                  no,
		"!tty_tickets":                                                 unknown,
		"new_thing":                                                    unknown,
		"pam_service=mine":                                             unknown,
		"two words":                                                    unknown,
		`passprompt="open`:                                             unknown,
		"new_thing, exempt_group=trusted":                              yes,
	} {
		if got := readDefaults(dana, text); got != want {
			t.Errorf("%s: %s, want %s", text, got, want)
		}
	}
}

func TestSudoRules(t *testing.T) {
	for rule, want := range map[string]bool{
		"(ALL : ALL) ALL":                   true,
		"(root) PASSWD: SETENV: /bin/a, /b": true,
		"(root) sudoedit /etc/hosts":        true,
		"(root) !ALL, /bin/a x y":           true,
		"(root) TIMEOUT=5 /bin/a":           true,
		"(root)":                            false,
		"(root) PASSWD:":                    false,
		"(root) NEWTAG: ALL":                false,
		"(root) /bin/a, NEWTAG: /bin/b":     false,
		"(root) NEWOPTION=1 ALL":            false,
		"(root) something":                  false,
		"(root) (again) ALL":                false,
		"ALL":                               false,
	} {
		if got := plainRule(rule); got != want {
			t.Errorf("%s: %v", rule, got)
		}
	}
}

func TestIsNumber(t *testing.T) {
	for text, want := range map[string]bool{"0": true, "00": true, "1": false, "": false, "root": false, "4294967296": false} {
		if got := isNumber(text, 0); got != want {
			t.Errorf("%q as 0: %v", text, got)
		}
	}
}

func TestDoasRules(t *testing.T) {
	for text, want := range map[string]keywire.Admin{
		"":                                             no,
		"# permit nopass dana\n":                       no,
		"permit dana\n":                                no,
		"permit persist keepenv :trusted\n":            no,
		"permit nopass dana\n":                         yes,
		"permit nopass 4242\n":                         yes,
		"permit nopass :trusted\n":                     yes,
		"permit nopass :4300 as root\n":                yes,
		"permit nopass 04242\n":                        yes, // doas reads numbers, not texts
		"permit nopass +4242\n":                        yes,
		"permit nopass :04300\n":                       yes,
		"permit nopass :04301\n":                       no,
		"permit nopass eve\npermit eve":                no,
		"permit nopass :others\n":                      no,
		"permit nopass keepenv root\n":                 no,
		"permit nopass dana cmd ls args -l\n":          yes,
		"permit nopass dana\ndeny dana\n":              yes, // whatever a later rule says
		"deny nopass dana\n":                           no,
		"  permit  setenv {A B=c} nopass dana # why\n": yes,
		"permit setenv { A } dana\n":                   no,
		"permit setenv { A nopass dana\n":              unknown,
		"permit setenv A } dana\n":                     unknown,
		"permit setenv":                                unknown,
		"permit nopass\n":                              unknown,
		"permit something dana\n":                      unknown,
		"allow dana\n":                                 unknown,
		"permit \"dana\"\n":                            unknown,
		"permit \\\nnopass dana\n":                     unknown,
	} {
		if got := readDoas(dana, text); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
}

func FuzzReadSudo(f *testing.F) {
	f.Add(withAll, "", 0)
	f.Add(defaults+`, passprompt="a, b"`+may+"    (root) PASSWD: /bin/a,\n        /bin/b\n", "", 0)
	f.Add(defaults+scoped+"    Defaults>root !lecture    Defaults!/usr/bin/id env_keep+=\"A B\""+may+"    (ALL) ALL\n", "", 0)
	f.Add("", "sudo-rs: Sorry, user root is not allowed to execute 'list' as dana on box.\n", 1)
	f.Fuzz(func(t *testing.T, out, errs string, exit int) {
		got := readSudo(dana, said{out, errs, exit})
		if got == no && (strings.Contains(out, "NOPASSWD") || strings.Contains(out, "!authenticate")) {
			t.Error("no, without a password")
		}
		if got == no && !strings.Contains(out+errs, "dana") {
			t.Error("no, and not about dana")
		}
	})
}

func FuzzReadScoped(f *testing.F) {
	f.Add("    Defaults>root !lecture    Defaults!/usr/bin/id env_keep+=\"A B\"")
	f.Fuzz(func(t *testing.T, text string) {
		if readScoped(dana, text+"    Defaults!/bin/a pam_service=mine") == no {
			t.Error("an unknown setting was passed over")
		}
	})
}

// printed is a value as sudo prints it.
func printed(value string) string {
	if strings.ContainsAny(value, " \t") {
		return `"` + strings.ReplaceAll(value, `"`, `\"`) + `"`
	}
	return strings.NewReplacer(":", `\:`, ",", `\,`, "=", `\=`, "#", `\#`, `"`, `\"`).Replace(value)
}

func FuzzValuesHideNothing(f *testing.F) {
	f.Add(`a \`, `, mailto=x\`)
	f.Add(`a\`, `"b" c`)
	f.Fuzz(func(t *testing.T, before, after string) {
		text := "passprompt=" + printed(before) + ", exempt_group=trusted, mailto=" + printed(after)
		if readDefaults(dana, text) == no {
			t.Errorf("%s: no, and the person is in the exempt group", text)
		}
	})
}

func FuzzReadDoas(f *testing.F) {
	f.Add("permit nopass setenv { A } :trusted as root cmd ls\n# x\ndeny eve")
	f.Fuzz(func(t *testing.T, text string) {
		if readDoas(dana, text+"\npermit nopass dana\n") == no {
			t.Error("a rule without a password was passed over")
		}
	})
}
