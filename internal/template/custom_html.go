package template

import (
	stdhtml "html"
	"regexp"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Accept only a small, explicit grammar. Rebuild each tag before filling:
// attribute names are static and all values quoted, even if the author
// left out quotes. A section can never remove part of a tag. Raw text
// elements and foreign namespaces have different escaping rules.
var (
	blockAttr = regexp.MustCompile(`^\s+([a-zA-Z][a-zA-Z0-9:_-]*)(?:\s*=\s*("[^"]*"|'[^']*'|[^\s'"=<>` + "`" + `]+))?`)
	tagEnd    = regexp.MustCompile(`^\s*/?>`)
)

func normalize(markup string) (string, error) {
	var out strings.Builder
	for len(markup) > 0 {
		i := strings.IndexByte(markup, '<')
		if i < 0 {
			out.WriteString(markup)
			break
		}
		out.WriteString(markup[:i])
		next, ok := writeTag(&out, markup[i:])
		if !ok {
			return "", kernel.Invalid("use simple HTML tags and put fields only in text, labels, picture keys or web links")
		}
		markup = next
	}
	return out.String(), nil
}

// A tag starts with an ASCII letter, followed by letters, digits or dashes.
func tagNameLength(s string) int {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
			continue
		}
		if i == 0 || c != '-' && (c < '0' || c > '9') {
			return i
		}
	}
	return len(s)
}

func writeTag(out *strings.Builder, s string) (string, bool) {
	s, closing := strings.CutPrefix(s[1:], "/")
	n := tagNameLength(s)
	if n == 0 {
		return "", false
	}
	name := strings.ToLower(s[:n])
	if strings.Contains(" base meta script style iframe xmp plaintext noscript noembed noframes svg math ", " "+name+" ") {
		return "", false
	}
	out.WriteByte('<')
	if closing {
		out.WriteByte('/')
	}
	out.WriteString(name)
	s = s[n:]
	for {
		if strings.HasPrefix(s, ">") {
			out.WriteByte('>')
			return s[1:], true
		}
		if end := tagEnd.FindString(s); end != "" {
			out.WriteString(end)
			return s[len(end):], true
		}
		a := blockAttr.FindStringSubmatch(s)
		if a == nil || closing {
			return "", false
		}
		key, value := strings.ToLower(a[1]), a[2]
		if strings.HasPrefix(value, `"`) || strings.HasPrefix(value, "'") {
			value = value[1 : len(value)-1]
		}
		decoded := stdhtml.UnescapeString(value)
		if !safePlace(name, key, value, decoded) {
			return "", false
		}
		out.WriteString(" " + key + `="` + stdhtml.EscapeString(decoded) + `"`)
		s = s[len(a[0]):]
	}
}

func safePlace(tag, key, value, decoded string) bool {
	if !strings.Contains(value, "{{") {
		return !strings.Contains(decoded, "{{")
	}
	if strings.Contains(value, "&") {
		return false
	}
	for _, place := range placeRE.FindAllStringSubmatch(value, -1) {
		if place[1] != "" {
			return false
		}
		switch key {
		case "title", "alt", "aria-label", "placeholder":
		case "href", "data-cz-file":
			if place[0] != value || key == "href" && tag != "a" {
				return false
			}
		default:
			return false
		}
	}
	return true
}
