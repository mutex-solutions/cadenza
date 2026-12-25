package publicpage

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// The page is written by hand (page.go), so each value is escaped here for
// the place it stands in: text and attribute values, addresses, and the JSON
// in a script element. The rules are those of html/template, byte for byte;
// the tests compare against it.

// markup is HTML this server made, written into the page as it is.
type markup string

var textEscaper = strings.NewReplacer(
	"\x00", "\uFFFD", `"`, "&#34;", "&", "&amp;", "'", "&#39;", "+", "&#43;", "<", "&lt;", ">", "&gt;")

// escText escapes a value for element text and for a quoted attribute.
func escText(s string) string { return textEscaper.Replace(s) }

// blockedLink stands in for an address that could run script.
const blockedLink = "#ZgotmplZ"

// escLink escapes an address for a quoted href, src or action. An address
// with a scheme other than http, https or mailto is replaced.
func escLink(s string) string {
	if scheme, _, ok := strings.Cut(s, ":"); ok && !strings.Contains(scheme, "/") &&
		!strings.EqualFold(scheme, "http") && !strings.EqualFold(scheme, "https") && !strings.EqualFold(scheme, "mailto") {
		s = blockedLink
	}
	return escAddress(s)
}

// escAddress escapes an address this server built, whatever its scheme.
func escAddress(s string) string { return escText(percentEncode(s)) }

// percentEncode keeps what an address may hold (letters, digits, reserved
// characters, valid escapes) and percent-encodes every other byte.
func percentEncode(s string) string {
	var b strings.Builder
	written := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case strings.IndexByte("!#$&*+,/:;=?@[]-._~", c) >= 0,
			'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9',
			c == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]):
			continue
		}
		b.WriteString(s[written:i])
		fmt.Fprintf(&b, "%%%02x", c)
		written = i + 1
	}
	if written == 0 {
		return s
	}
	b.WriteString(s[written:])
	return b.String()
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

var scriptTag = regexp.MustCompile(`(?i)<(/?)script`)

// scriptJSON is v as JSON for a script element. encoding/json escapes <, >
// and & itself; a value that can't be written becomes null with the reason
// in a comment that can't close the element.
func scriptJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		reason := scriptTag.ReplaceAllString(err.Error(), `\x3C${1}script`)
		reason = strings.ReplaceAll(reason, "*/", "* /")
		reason = strings.ReplaceAll(reason, "<!--", `\x3C!--`)
		return " /* " + reason + " */null "
	}
	if len(b) == 0 {
		return " null "
	}
	out := strings.NewReplacer("\u2028", `\u2028`, "\u2029", `\u2029`).Replace(string(b))
	first, _ := utf8.DecodeRune(b)
	last, _ := utf8.DecodeLastRune(b)
	if identPart(first) || identPart(last) {
		return " " + out + " "
	}
	return out
}

// identPart reports whether r could join a JavaScript name or number next
// to it, so that the value is set apart with spaces.
func identPart(r rune) bool {
	return r == '$' || r == '_' || '0' <= r && r <= '9' || 'A' <= r && r <= 'Z' || 'a' <= r && r <= 'z'
}
