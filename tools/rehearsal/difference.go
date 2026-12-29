package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// What can be different after the upgrade.
const (
	lost     = "lost"      // was there before
	gained   = "gained"    // an item, row or answer that was not there before
	changed  = "changed"   // another value
	newField = "new field" // a field old servers did not send
)

// oneOrder is what a list had when only its order changed.
const oneOrder = "one order"

// newestFirst is what a list has now when its items are sorted by time.
const newestFirst = "newest first"

// difference is one thing that is not as before. where has no ids in it, so
// equal differences are counted together.
type difference struct {
	where, kind string
	asked       string // who asked and for what, with their ids, for rules only, never shown
	itemID      string // enclosing list item, used for comparisons only, never shown
	was, is     string
	row         row // the old database row or the object the value is in, for rules that look at more of it
	now         row // that object as it is now
}

type differences []difference

func (d *differences) add(x difference) { *d = append(*d, x) }

// idPattern is an id of ours: a short prefix and random characters, or a file's hash.
var idPattern = regexp.MustCompile(`\b[a-z]{1,4}_[A-Za-z0-9_-]{8,}|\b[0-9a-f]{64}\b`)

func namelessPath(p string) string {
	p, _, _ = strings.Cut(p, "?cursor")
	return idPattern.ReplaceAllString(p, "{id}")
}

// compareAnswers compares two sets of API answers, by who asked and the path.
func compareAnswers(before, after map[string][]byte) differences {
	var out differences
	for _, k := range slices.Sorted(maps.Keys(before)) {
		is, ok := after[k]
		if !ok {
			out.add(difference{where: namelessPath(k), kind: lost, was: "an answer"})
			continue
		}
		var a, b any
		if json.Unmarshal(before[k], &a) != nil || json.Unmarshal(is, &b) != nil {
			a, b = string(before[k]), string(is)
		}
		start := len(out)
		out.compare(namelessPath(k), a, b)
		for i := start; i < len(out); i++ {
			out[i].asked = k
		}
	}
	for _, k := range slices.Sorted(maps.Keys(after)) {
		if _, ok := before[k]; !ok {
			out.add(difference{where: namelessPath(k), kind: gained, is: clip(string(after[k]), 200)})
		}
	}
	return out
}

func (d *differences) compare(where string, a, b any) {
	switch was := a.(type) {
	case map[string]any:
		if is, ok := b.(map[string]any); ok {
			d.compareObjects(where, was, is)
			return
		}
	case []any:
		if is, ok := b.([]any); ok {
			d.compareLists(where, was, is)
			return
		}
	case string:
		if is, ok := b.(string); ok && unsigned(was) == unsigned(is) {
			return
		}
	}
	if show(a) != show(b) {
		d.add(difference{where: where, kind: changed, was: show(a), is: show(b)})
	}
}

func (d *differences) compareObjects(where string, a, b map[string]any) {
	defer d.of(a, b, len(*d))
	for k, v := range a {
		if is, ok := b[k]; ok {
			d.compare(where+" "+k, v, is)
		} else {
			d.add(difference{where: where + " " + k, kind: lost, was: show(v)})
		}
	}
	for k, v := range b {
		if _, ok := a[k]; !ok {
			d.add(difference{where: where + " " + k, kind: newField, is: show(v)})
		}
	}
}

// compareLists pairs objects by their id, so one missing row is one
// difference, and says when the rows that stayed are in another order.
func (d *differences) compareLists(where string, a, b []any) {
	was, okA := byID(a)
	is, okB := byID(b)
	if !okA || !okB {
		d.compareInOrder(where, a, b)
		return
	}
	reports := strings.HasSuffix(where, " /reports reports")
	cut := !reports && cutAtATie(was, is)
	for _, id := range was.ids {
		if x, ok := is.items[id]; ok {
			start := len(*d)
			d.compare(where+"[]", was.items[id], x)
			for i := start; i < len(*d); i++ {
				if (*d)[i].itemID == "" {
					(*d)[i].itemID = id
				}
			}
		} else if !cut {
			d.add(difference{where: where + "[]", kind: lost, was: show(was.items[id])})
		}
	}
	for _, id := range is.ids {
		if _, ok := was.items[id]; !ok && !cut {
			d.add(difference{where: where + "[]", kind: gained, is: show(is.items[id])})
		}
	}
	if stayed(was, is) != stayed(is, was) && (reports || times(was, is) != times(is, was)) {
		d.add(difference{where: where, kind: changed, was: oneOrder, is: orderNow(is)})
	}
}

func orderNow(is identified) string {
	if isNewestFirst(is) {
		return newestFirst
	}
	return "another order"
}

// cutAtATie says that two lists of one length differ only in which items of
// their last millisecond they still have: a list that ends after so many
// items may take either.
func cutAtATie(was, is identified) bool {
	if len(was.ids) != len(is.ids) || len(was.ids) == 0 {
		return false
	}
	at := func(l identified, id string) string {
		item, _ := l.items[id].(map[string]any)
		return show(item["updated_at"])
	}
	last := at(was, was.ids[len(was.ids)-1])
	if last == "null" || last != at(is, is.ids[len(is.ids)-1]) {
		return false
	}
	odd := func(a, b identified) bool {
		return slices.ContainsFunc(a.ids, func(id string) bool { _, ok := b.items[id]; return !ok && at(a, id) != last })
	}
	return !odd(was, is) && !odd(is, was)
}

// of notes which object the differences from this one on belong to, unless they are in one inside it.
func (d *differences) of(was, now map[string]any, from int) {
	for i := from; i < len(*d); i++ {
		if (*d)[i].row == nil {
			(*d)[i].row, (*d)[i].now = was, now
		}
	}
}

func (d *differences) compareInOrder(where string, a, b []any) {
	if len(a) != len(b) {
		d.add(difference{where: where, kind: changed, was: show(a), is: show(b)})
		return
	}
	for i := range a {
		d.compare(where+"[]", a[i], b[i])
	}
}

type identified struct {
	ids   []string
	items map[string]any
}

func byID(list []any) (identified, bool) {
	out := identified{items: map[string]any{}}
	for _, it := range list {
		m, _ := it.(map[string]any)
		id, _ := m["id"].(string)
		if _, twice := out.items[id]; id == "" || twice {
			return out, false
		}
		out.ids = append(out.ids, id)
		out.items[id] = it
	}
	return out, true
}

// stayed is the order of a's items that b has too.
func stayed(a, b identified) string {
	var ids []string
	for _, id := range a.ids {
		if _, ok := b.items[id]; ok {
			ids = append(ids, id)
		}
	}
	return strings.Join(ids, " ")
}

// times is when a's items that b has too were updated, or made if that is all
// they say, in order. Lists are sorted by it, and items of the same millisecond may stand either way.
func times(a, b identified) string {
	var out []string
	for _, id := range a.ids {
		if _, ok := b.items[id]; !ok {
			continue
		}
		item, _ := a.items[id].(map[string]any)
		at, ok := item["updated_at"]
		if !ok {
			at, ok = item["created_at"]
		}
		if !ok {
			return stayed(a, b)
		}
		out = append(out, show(at))
	}
	return strings.Join(out, " ")
}

func isNewestFirst(l identified) bool {
	return slices.IsSortedFunc(l.ids, func(a, b string) int {
		at := func(id string) float64 {
			item, _ := l.items[id].(map[string]any)
			t, _ := item["updated_at"].(float64)
			return t
		}
		return cmp.Compare(at(b), at(a))
	})
}

var link = regexp.MustCompile(`(?:https?://|/)[^\s"'<>]*\?[^\s"'<>]*`)

// unsigned drops the signature and its end from the links in a text: they are new each time.
func unsigned(s string) string {
	return link.ReplaceAllStringFunc(s, func(l string) string {
		address, query, _ := strings.Cut(l, "?")
		q, err := url.ParseQuery(strings.ReplaceAll(query, "&amp;", "&"))
		if err != nil {
			return l
		}
		q.Del("exp")
		q.Del("sig")
		return address + "?" + q.Encode()
	})
}

// group is equal differences together.
type group struct {
	difference
	count int
	why   string // set when a rule expects it
}

func (g group) String() string {
	s := fmt.Sprintf("%d × %s %s", g.count, g.where, g.kind)
	switch g.kind {
	case lost:
		s += ": " + clip(g.was, 160)
	case changed:
		was, is := fromWhereTheyDiffer(g.was, g.is)
		s += fmt.Sprintf(": %q → %q", clip(was, 110), clip(is, 110))
	default:
		s += ": " + clip(g.is, 160)
	}
	return s
}

// fromWhereTheyDiffer leaves out the beginning two long texts share, but for its last characters.
func fromWhereTheyDiffer(a, b string) (was, is string) {
	const keep = 30
	x, y := []rune(a), []rune(b)
	n := 0
	for n < len(x) && n < len(y) && x[n] == y[n] {
		n++
	}
	if n <= 2*keep {
		return a, b
	}
	return "…" + string(x[n-keep:]), "…" + string(y[n-keep:])
}

// sort splits differences into those the rules expect and the others.
func (d differences) sort(rules []rule) (expected, open []group) {
	groups := map[string]*group{}
	for _, x := range d {
		why := explain(rules, x)
		if why != "" || x.kind == newField {
			x.where = withoutPerson(x.where)
		}
		key := x.where + "|" + x.kind + "|" + why
		if g := groups[key]; g != nil {
			g.count++
			continue
		}
		groups[key] = &group{difference: x, count: 1, why: why}
	}
	for _, k := range slices.Sorted(maps.Keys(groups)) {
		if g := groups[k]; g.why != "" {
			expected = append(expected, *g)
		} else {
			open = append(open, *g)
		}
	}
	return expected, open
}

// withoutPerson keeps only what kind of reader asked: which person matters
// only for problems.
func withoutPerson(where string) string {
	who, path, ok := strings.Cut(where, " /")
	switch {
	case !ok:
		return where
	case strings.HasPrefix(who, "an agent of "):
		who = "an agent"
	case strings.Contains(who, " probing "):
		who = "reading somebody else's"
	case who != "anyone":
		who = "a person"
	}
	return who + " /" + path
}

// rule says why one kind of difference is right.
type rule struct {
	by    string // the release that made the change; empty: every upgrade may
	where *regexp.Regexp
	kind  string
	when  func(difference) bool // nil: always
	why   string
}

func explain(rules []rule, d difference) string {
	for _, r := range rules {
		if r.kind == d.kind && r.where.MatchString(d.where) && (r.when == nil || r.when(d)) {
			return r.why
		}
	}
	return ""
}
