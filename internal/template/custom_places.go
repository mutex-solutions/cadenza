package template

import (
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A place keeps a slice of the markup before it. Sections also keep the
// distance to their closing place, so rows never search the markup again.
type place struct {
	prefix, op, key string
	close           int
}

func parsePlaces(s string, saving bool) ([]place, error) {
	var places []place
	var stack []int
	for {
		i := strings.Index(s, "{{")
		if i < 0 {
			break
		}
		idx := placeRE.FindStringSubmatchIndex(s[i:])
		if idx == nil || idx[0] != 0 {
			return nil, kernel.Invalid("check the field names in the HTML")
		}
		if saving && len(places) == 300 {
			return nil, kernel.Invalid("use at most 300 places in the block HTML")
		}
		prefix := s[:i]
		s = s[i:]
		p := place{prefix: prefix, op: s[idx[2]:idx[3]], key: s[idx[4]:idx[5]]}
		switch p.op {
		case "#", "^":
			if len(stack) == 30 {
				return nil, kernel.Invalid("nest at most 30 sections in the block HTML")
			}
			stack = append(stack, len(places))
		case "/":
			if len(stack) == 0 {
				return nil, kernel.Invalid("unexpected place %q", p.key)
			}
			start := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if places[start].key != p.key {
				return nil, kernel.Invalid("close the section for %q", places[start].key)
			}
			places[start].close = len(places) - start
		}
		places = append(places, p)
		s = s[idx[1]:]
	}
	if len(stack) > 0 {
		return nil, kernel.Invalid("close the section for %q", places[stack[len(stack)-1]].key)
	}
	return append(places, place{prefix: s}), nil
}

func expand(out *fillBuffer, places []place, fields []Field, m map[string]any, left *int) error {
	for len(places) > 0 {
		p := places[0]
		out.add(p.prefix)
		if out.size > maxFilled {
			return kernel.Invalid("filled block exceeds 512 KB")
		}
		if p.key == "" || p.op == "/" {
			return nil
		}
		if *left == 0 {
			return kernel.Invalid("shorten the lists or use fewer places: a filled block can have at most 20,000 places")
		}
		*left--
		f, ok := field(fields, p.key)
		if !ok {
			return kernel.Invalid("unexpected place %q", p.key)
		}
		v := m[p.key]
		body := places[1 : p.close+1]
		places = places[p.close+1:]
		switch p.op {
		case "":
			if err := out.addField(f, p.prefix, v); err != nil {
				return err
			}
		case "^":
			target := out
			if !empty(v) {
				target = new(fillBuffer)
			}
			if err := expand(target, body, fields, m, left); err != nil {
				return err
			}
		case "#":
			if err := expandList(out, body, f, v, left); err != nil {
				return err
			}
		}
	}
	return nil
}

func expandList(out *fillBuffer, body []place, f Field, v any, left *int) error {
	if f.Type != "list" {
		return kernel.Invalid("%q is not a list", f.Name)
	}
	rows, _ := v.([]any)
	if len(rows) == 0 {
		return expand(new(fillBuffer), body, f.Fields, nil, left)
	}
	for _, row := range rows {
		obj, _ := row.(map[string]any)
		if err := expand(out, body, f.Fields, obj, left); err != nil {
			return err
		}
	}
	return nil
}
