package mention

import "strings"

// blockTags begin HTML that goes on to the next blank line (CommonMark 4.6).
var blockTags = words(`address article aside base basefont blockquote body caption center col colgroup dd details dialog dir div dl dt
	fieldset figcaption figure footer form frame frameset h1 h2 h3 h4 h5 h6 head header hr html iframe legend li link main menu
	menuitem nav noframes ol optgroup option p param search section summary table tbody td tfoot th thead title tr track ul`)

// special are the kinds of HTML that aren't tags, by how they begin and end.
var special = []struct{ start, end string }{{"<!--", "-->"}, {"<?", "?>"}, {"<![cdata[", "]]>"}, {"<!", ">"}}

// rawTags begin HTML that goes on until one of them closes.
var rawTags = words("pre script style textarea")

// endsHTML reports whether a block of HTML that ends with until does so in line.
func endsHTML(line, until string) bool {
	line = strings.ToLower(line)
	if until != rawEnd {
		return strings.Contains(line, until)
	}
	for tag := range rawTags {
		if strings.Contains(line, "</"+tag+">") {
			return true
		}
	}
	return false
}

// rawEnd stands for the end of any of the rawTags.
const rawEnd = "</"

// isSpecial: a "<!" is HTML only before a letter, as in <!DOCTYPE.
func isSpecial(s, start string) bool { return start != "<!" || len(s) > 2 && isLetter(s[2]) }

// htmlBlock reports whether s begins a block of HTML, and what ends it: ""
// for a blank line.
func htmlBlock(s string, inParagraph bool) (until string, ok bool) {
	if !strings.HasPrefix(s, "<") {
		return "", false
	}
	low := strings.ToLower(s)
	for _, k := range special {
		if strings.HasPrefix(low, k.start) && isSpecial(s, k.start) {
			return k.end, true
		}
	}
	until, ok, raw := tagBlock(low)
	if ok || raw {
		return until, ok
	}
	end, whole := tagEnd(s)
	return "", whole && !inParagraph && strings.Trim(s[end:], space) == ""
}

// tagBlock is htmlBlock for the tags that begin one by their name.
// raw: it is one of the rawTags, whose closing tag begins none.
func tagBlock(low string) (until string, ok, raw bool) {
	name := strings.TrimPrefix(low[1:], "/")
	n := 0
	for n < len(name) && isAlnum(name[n]) {
		n++
	}
	name, after := name[:n], name[n:]
	ends := after == "" || strings.ContainsAny(after[:1], " \t\r>")
	if rawTags[name] {
		return rawEnd, ends && !strings.HasPrefix(low, "</"), true
	}
	return "", blockTags[name] && (ends || strings.HasPrefix(after, "/>")), false
}

// angleEnd is where the HTML or the address in angle brackets that s begins
// with ends. When it is neither, n is how far that took to see.
func angleEnd(s string) (n int, ok bool) {
	for _, k := range special {
		if len(s) < len(k.start) || !strings.EqualFold(s[:len(k.start)], k.start) || !isSpecial(s, k.start) {
			continue
		}
		from := len(k.start)
		if k.start == "<!--" {
			from = 2 // <!--> is whole
		}
		if i := strings.Index(s[from:], k.end); i >= 0 {
			return from + i + len(k.end), true
		}
		n = len(s)
	}
	tag, ok := tagEnd(s)
	if ok {
		return tag, true
	}
	if i := strings.IndexAny(s[1:], "<> \t\r\n"); i > 0 && s[1+i] == '>' && isAddress(s[1:1+i]) {
		return i + 2, true
	}
	return max(n, tag), false
}

// isAddress reports whether <s> is a link: https://example.com or mai@example.com.
func isAddress(s string) bool {
	if scheme, _, ok := strings.Cut(s, ":"); ok && len(scheme) >= 2 && isLetter(s[0]) && onlyWith(scheme, "+.-") {
		return true
	}
	user, host, ok := strings.Cut(s, "@")
	return ok && user != "" && onlyWith(user, ".!#$%&'*+/=?^_`{|}~-") && isAlnum((host + " ")[0]) && onlyWith(host, ".-")
}

// onlyWith reports whether s has only letters, digits and the marks given.
func onlyWith(s, marks string) bool {
	for i := range len(s) {
		if !isAlnum(s[i]) && strings.IndexByte(marks, s[i]) < 0 {
			return false
		}
	}
	return true
}

// tagEnd is where the tag that s begins with ends.
func tagEnd(s string) (n int, ok bool) {
	i := 1
	closing := strings.HasPrefix(s, "</")
	if closing {
		i = skipSpace(s, i+1)
	}
	if i >= len(s) || !isLetter(s[i]) {
		return i, false
	}
	for i < len(s) && (isAlnum(s[i]) || s[i] == '-') {
		i++
	}
	for !closing {
		next, more := attributeEnd(s, i)
		if !more {
			break
		}
		if next < 0 {
			return len(s), false
		}
		i = next
	}
	i = skipSpace(s, i)
	if !closing && strings.HasPrefix(s[i:], "/") {
		i++
	}
	return min(i+1, len(s)), strings.HasPrefix(s[i:], ">")
}

// attributeEnd is where the attribute after s[:i] ends, or -1 when its value
// never does.
func attributeEnd(s string, i int) (end int, ok bool) {
	at := skipSpace(s, i)
	if at == i || at >= len(s) || !isLetter(s[at]) && s[at] != '_' && s[at] != ':' {
		return i, false
	}
	for at < len(s) && (isNameByte(s[at]) || s[at] == ':') {
		at++
	}
	value := skipSpace(s, at)
	if value >= len(s) || s[value] != '=' {
		return at, true
	}
	return valueEnd(s, skipSpace(s, value+1))
}

func valueEnd(s string, value int) (end int, ok bool) {
	if value < len(s) && (s[value] == '"' || s[value] == '\'') {
		n := strings.IndexByte(s[value+1:], s[value])
		if n < 0 {
			return -1, true
		}
		return value + n + 2, true
	}
	n := strings.IndexAny(s[value:], " \t\r\n\"'=<>`")
	if n <= 0 {
		return -1, true
	}
	return value + n, true
}

func skipSpace(s string, i int) int {
	for i < len(s) && strings.IndexByte(" \t\r\n", s[i]) >= 0 {
		i++
	}
	return i
}

// Code and link text is not prose, even when the renderer strips the tags.
func (s *inline) tag(raw string) {
	name, closing := strings.CutPrefix(raw[1:], "/")
	name = strings.TrimLeft(name, space)
	if i := strings.IndexAny(name, space+"/>"); i >= 0 {
		name = name[:i]
	}
	var depth *int
	switch strings.ToLower(name) {
	case "code":
		depth = &s.codeDepth
	case "a":
		depth = &s.linkDepth
	default:
		return
	}
	if closing {
		*depth = max(0, *depth-1)
	} else if !strings.HasSuffix(raw, "/>") {
		*depth++
	}
}
