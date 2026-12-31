package keywire

import (
	"crypto/ed25519"
	"regexp"
	"strings"
	"unicode/utf8"
)

// The limits of a request, in bytes and seconds.
const (
	MaxRequest = 16 << 10 // as it is written: a quote, a backslash, a tab and a line break are two each
	MaxSays    = 200
	MaxCommand = 8 << 10
	keySize    = 1216      // an X-Wing public key
	maxNumber  = 1<<53 - 1 // the apps count no further exactly
	helperSize = 16        // letters of a helper's name
	hexDigits  = "0123456789abcdef"
)

// Emoji bases, without keycap characters, regional indicators or modifiers.
// Go has no Emoji property. Keep the same rule as the card for joined signs.
const emoji = `[©®‼⁉™ℹ↔-↙↩-↪⌚-⌛⌨⏏⏩-⏳⏸-⏺Ⓜ▪-▫▶◀◻-◾☀-☄☎☑☔-☕☘☝☠☢-☣☦☪☮-☯☸-☺♀♂♈-♓♟-♠♣♥-♦♨♻♾-♿⚒-⚗⚙⚛-⚜⚠-⚡⚧⚪-⚫⚰-⚱⚽-⚾` +
	`⛄-⛅⛈⛎-⛏⛑⛓-⛔⛩-⛪⛰-⛵⛷-⛺⛽✂✅✈-✍✏✒✔✖✝✡✨✳-✴❄❇❌❎❓-❕❗❣-❤➕-➗➡➰➿⤴-⤵⬅-⬇⬛-⬜⭐⭕〰〽㊗㊙🀄🃏🅰-🅱🅾-🅿🆎🆑-🆚🈁-🈂🈚🈯🈲-🈺🉐-🉑` +
	`🌀-🌡🌤-🎓🎖-🎗🎙-🎛🎞-🏰🏳-🏵🏷-🏺🐀-📽📿-🔽🕉-🕎🕐-🕧🕯-🕰🕳-🕺🖇🖊-🖍🖐🖕-🖖🖤-🖥🖨🖱-🖲🖼🗂-🗄🗑-🗓🗜-🗞🗡🗣🗨🗯🗳🗺-🙏🚀-🛅🛋-🛒🛕-🛘🛜-🛥🛩🛫-🛬🛰🛳-🛼` +
	`🟠-🟫🟰🤌-🤺🤼-🥅🥇-🧿🩰-🩼🪀-🪊🪎-🫆🫈🫍-🫜🫟-🫪🫯-🫸][\x{fe0e}\x{fe0f}]?[🏻-🏿]?`

var joined = regexp.MustCompile(emoji + `(?:\x{200d}` + emoji + `)*`)
var notText = regexp.MustCompile(`[^ \p{L}\p{Nd}\p{M}\p{P}\p{S}\x{200d}]`)
var hidden = regexp.MustCompile(`[\x{200d}\x{e0100}-\x{e01ef}\x{034f}\x{115f}\x{1160}\x{17b4}\x{17b5}\x{180b}-\x{180d}\x{180f}\x{2800}\x{3164}\x{fe00}-\x{fe0f}\x{ffa0}\x{1bca0}-\x{1bca3}\x{1d159}\x{1d173}-\x{1d17a}]`)

// shows finds more than spaces, the signs that go onto a letter and the letters
// that show nothing by themselves.
func shows(s string) bool { return seen.MatchString(hidden.ReplaceAllString(s, "")) }

var seen = regexp.MustCompile(`[^\p{Z}\p{M}\p{C}]`)

func freeText(s string, limit int) bool {
	return len(s) <= limit && utf8.ValidString(s) && !notText.MatchString(s) && (!hidden.MatchString(s) || !hidden.MatchString(joined.ReplaceAllString(s, "*")))
}

// plain is for everything a program wrote: visible ASCII and spaces.
func plain(all ...string) bool {
	for _, s := range all {
		for i := range len(s) {
			if s[i] < 0x20 || s[i] > 0x7e {
				return false
			}
		}
	}
	return true
}

func counts(all ...int64) bool {
	for _, n := range all {
		if n < 0 || n > maxNumber {
			return false
		}
	}
	return true
}

func helperName(s string) bool { return len(s) == helperSize && strings.Trim(s, hexDigits) == "" }

// ShownText reports whether an agent's text fits and has a letter that shows. It
// is one rule for everything an agent says: its name, its reason, its labels.
func ShownText(s string, limit int) bool { return freeText(s, limit) && shows(s) }

// argument is the same rule for a part of a command, which may also be empty
// or plain spaces: a card shows both.
func argument(s string) bool {
	return freeText(argumentWhitespace.Replace(s), MaxCommand)
}

var namePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

var argumentWhitespace = strings.NewReplacer("\n", " ", "\t", " ")

// CanonicalCommand reports whether a card can show the command exactly as it
// runs: whole paths, and only letters that show.
func CanonicalCommand(argv []string, program, folder string) bool {
	if len(argv) == 0 || argv[0] == "" || !strings.HasPrefix(program, "/") || !strings.HasPrefix(folder, "/") || hidden.MatchString(program) || hidden.MatchString(folder) || !freeText(program, MaxRequest) || !freeText(folder, MaxRequest) {
		return false
	}
	n := 0
	for _, a := range argv {
		n += len(a) + 1
		if n > MaxCommand || !argument(a) {
			return false
		}
	}
	return true
}

func (r Request) identityFits() bool {
	return helperName(r.Helper) && CanonicalHTTPS(r.Server) && r.Account != "" && r.ID != "" && r.Machine != "" && r.Session != "" &&
		plain(r.ID, r.Account, r.Machine, r.Session) && ShownText(r.Agent, MaxSays)
}

func (r Request) fits() bool {
	return len(r.Key) == keySize && r.identityFits() && namePattern.MatchString(r.Name) && r.planFits() && r.Duration.Valid() &&
		ShownText(r.Why, MaxSays) && counts(r.Asked, r.Deadline) && r.Asked < r.Deadline && r.Deadline-r.Asked <= AnswerSeconds
}

func (s Statement) noCommand() bool { return len(s.Argv) == 0 && s.Program == "" && s.Folder == "" }
func (s Statement) startFits() bool {
	if s.Attempt == 0 || s.Reason != "" || s.Result != "" || s.Status != 0 || s.Uses != 0 || (s.Kind != Run && s.Kind != Automatic) {
		return false
	}
	if s.Method == Fill {
		return s.noCommand()
	}
	return (s.Method == Env || s.Method == Stdin) && (s.noCommand() && s.Kind == Run || CanonicalCommand(s.Argv, s.Program, s.Folder))
}
func (s Statement) reportFits() bool {
	if s.Attempt == 0 || s.Uses != 0 {
		return false
	}
	if s.Method == Fill {
		return s.fillReportFits()
	}
	return s.Method == "" && !s.Submitted && s.Page == "" && s.runReportFits()
}

func (s Statement) runReportFits() bool {
	if s.Result == Failed { // by itself, or why its computer ended it
		return s.Status > 0 && s.Status <= 255 && (s.Reason == "" || s.Reason == Stopped || s.Reason == Expired || s.Reason == Lost || s.Reason == Unheard)
	}
	return s.Reason == "" && s.Status == 0 && (s.Result == Running || s.Result == Worked || s.Result == DidNotRun)
}
func (s Statement) checkOrEnd() bool {
	if s.Attempt != 0 || s.Result != "" {
		return false
	}
	if s.Op == OpCheck {
		return s.Reason == ""
	}
	switch s.Reason {
	case EndDeadline, EndLost, EndCancel, EndLogout:
		return s.Op == OpEnd
	}
	return false
}
func (s Statement) fits() bool {
	if s.ID == "" || !plain(s.ID) || !helperName(s.Helper) || !counts(s.At, s.Attempt, int64(s.Uses), int64(s.Status)) || s.Status > 999 {
		return false
	}
	if s.Op == OpReport {
		return s.noCommand() && s.Kind == "" && s.reportFits()
	}
	if s.Page != "" || s.Submitted {
		return false
	}
	if s.Op == OpStart {
		return s.startFits()
	}
	if !s.noCommand() || s.Method != "" || s.Kind != "" {
		return false
	}
	return s.checkOrEnd()
}

func (p Pair) fits() bool {
	for _, s := range []string{p.Server, p.Account, p.Machine, p.User, p.OS} {
		if s == "" || !plain(s) {
			return false
		}
	}
	return len(p.Public) == ed25519.PublicKeySize && p.Helper == HelperID(p.Public) && counts(p.At)
}
