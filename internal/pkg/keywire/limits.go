package keywire

import (
	"crypto/ed25519"
	"strings"
	"unicode/utf8"
)

// The limits of a request, in bytes and seconds.
const (
	maxBody    = 4096
	maxSays    = 200
	maxLabel   = 60
	maxSeconds = 600
	keySize    = 1216      // an X-Wing public key
	maxNumber  = 1<<53 - 1 // the apps count no further exactly
	helperSize = 16        // letters of a helper's name
	hexDigits  = "0123456789abcdef"
)

// refused are the letters no words of an agent and no label may have: they
// don't show, or change how the rest shows. A fixed list, for Go and the apps
// know different versions of Unicode.
var refused = [][2]rune{
	{0x0000, 0x001f}, {0x007f, 0x009f}, {0x00ad, 0x00ad}, {0x061c, 0x061c}, {0x180e, 0x180e}, {0x200b, 0x200f}, {0x2028, 0x202e},
	{0x2060, 0x206f}, {0xe000, 0xf8ff}, {0xfeff, 0xfeff}, {0xfff9, 0xfffb}, {0xe0000, utf8.MaxRune},
}

func freeText(s string, limit int) bool {
	return len(s) <= limit && utf8.ValidString(s) && !strings.ContainsFunc(s, func(c rune) bool {
		for _, r := range refused {
			if c >= r[0] && c <= r[1] {
				return true
			}
		}
		return false
	})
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

func (r Request) fits() bool {
	if len(r.Fields) != 1 || len(r.Key) != keySize || !helperName(r.Helper) {
		return false
	}
	switch r.Admin {
	case AdminNo, AdminUnknown, AdminYes:
	default:
		return false
	}
	return plain(r.ID, r.Server, r.Account, r.Machine, r.Profile, r.Address, r.Fields[0].Name) && plain(r.Methods...) &&
		freeText(r.Fields[0].Label, maxLabel) && freeText(r.SaysAgent, maxSays) && freeText(r.SaysTask, maxSays) && freeText(r.SaysWhy, maxSays) &&
		counts(r.Asked, r.Deadline) && r.Asked < r.Deadline && r.Deadline-r.Asked <= maxSeconds
}

func (s Statement) fits() bool {
	switch s.Reason {
	case "":
		if s.Op == OpEnd {
			return false
		}
	case EndExit, EndDeadline, EndStop, EndClock, EndAdmin, EndEcho, EndLost:
		if s.Op != OpEnd {
			return false
		}
	default:
		return false
	}
	return plain(s.ID) && helperName(s.Helper) && counts(s.At, int64(s.Uses), int64(s.Status)) && s.Status <= 999
}

func (p Pair) fits() bool {
	for _, s := range []string{p.Server, p.Account, p.Machine, p.User, p.OS} {
		if s == "" || !plain(s) {
			return false
		}
	}
	return len(p.Public) == ed25519.PublicKeySize && p.Helper == HelperID(p.Public) && counts(p.At)
}
