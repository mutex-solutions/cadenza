package drawing

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func local(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "#") || strings.HasPrefix(s, "data:") && !drawingInside(s)
}

func safeCSS(s string) bool {
	lower := strings.ToLower(s)
	if strings.Contains(lower, "image-set(") || strings.ContainsAny(s, "\\\x00") || strings.Contains(s, "/*") || strings.Contains(lower, "@import") {
		return false
	}
	for {
		before, rest, found := strings.Cut(lower, "(")
		if !found {
			return true
		}
		lower = rest
		if !strings.HasSuffix(strings.TrimRight(before, " \t\r\n\f"), "url") {
			continue
		}
		end := strings.IndexAny(rest, "()")
		if end < 0 || rest[end] != ')' {
			return false
		}
		address, whole := unquoted(strings.TrimSpace(rest[:end]))
		if !whole || !local(address) {
			return false
		}
		lower = rest[end+1:]
	}
}

// unquoted is an address without its quotes. It isn't whole when they don't
// match: a bracket inside them, as in url("#a)"), would end the address too early.
func unquoted(s string) (address string, whole bool) {
	if s == "" || !strings.ContainsAny(s[:1], `'"`) {
		return s, !strings.ContainsAny(s, `'"`)
	}
	if len(s) < 2 || s[len(s)-1] != s[0] {
		return "", false
	}
	address = s[1 : len(s)-1]
	return address, !strings.ContainsAny(address, `'"`)
}

// CheckSVG accepts only the static subset exported by the editor.
func CheckSVG(b []byte) error {
	bad := kernel.Invalid("expected a self-contained drawing picture")
	if len(b) > MaxSVG {
		return tooLarge("the picture of this drawing", len(b), MaxSVG)
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	depth := 0
	root, style := false, false
	var css strings.Builder
	parts := newSVGParts()
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) && root && depth == 0 {
			return parts.check()
		}
		if err != nil {
			return bad
		}
		switch v := tok.(type) {
		case xml.StartElement:
			if !validStart(v, depth, root, style) {
				return bad
			}
			root = true
			parts.start(v)
			depth++
			style = v.Name.Local == "style"
			if style {
				css.Reset()
			}
		case xml.EndElement:
			depth--
			parts.end()
			if style && !safeCSS(css.String()) {
				return bad
			}
			if style {
				parts.styled = append(parts.styled, named(css.String())...)
			}
			style = false
		default:
			if !validContent(tok, root, depth, style, &css) {
				return bad
			}
		}
	}
}

func validStart(v xml.StartElement, depth int, root, style bool) bool {
	if style || depth > 128 || depth == 0 && (root || v.Name.Local != "svg") {
		return false
	}
	if v.Name.Space != "" && v.Name.Space != "http://www.w3.org/2000/svg" {
		return false
	}
	switch v.Name.Local {
	case "svg", "g", "defs", "symbol", "desc", "title", "path", "rect", "ellipse", "circle", "polygon", "polyline", "line", "text", "tspan", "image", "use", "clipPath", "mask", "pattern", "linearGradient", "radialGradient", "stop", "marker", "filter", "feColorMatrix", "feGaussianBlur", "style":
	default:
		return false
	}
	for _, a := range v.Attr {
		if !safeAttribute(a) {
			return false
		}
	}
	return true
}

func safeAttribute(a xml.Attr) bool {
	k := strings.ToLower(a.Name.Local)
	if strings.HasPrefix(k, "on") || k == "base" || k == "src" || k == "href" && !local(a.Value) {
		return false
	}
	// A part is named by id alone. Viewers differ on xml:id, and take no other
	// spelling for a name, so which part a reference means would be unsure.
	if k == "id" && a.Name != (xml.Name{Local: "id"}) {
		return false
	}
	return safeCSS(a.Value)
}

func validContent(tok xml.Token, root bool, depth int, style bool, css *strings.Builder) bool {
	switch v := tok.(type) {
	case xml.CharData:
		if style {
			css.Write(v)
		} else if depth == 0 && len(bytes.TrimSpace(v)) != 0 {
			return false
		}
	case xml.ProcInst:
		return !root && v.Target == "xml"
	case xml.Directive:
		return false
	}
	return true
}
