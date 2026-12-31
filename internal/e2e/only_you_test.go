package e2e

// The library's filter Only you says "No one else can open it or see its title". Its other
// tests compare it with the sign beside the row, which comes from the same
// rules. Here everybody asks for every artifact with the calls they usually
// make, and the filter has to agree with the answers.

import (
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// whoOpens asks everybody but Long and the session that made it, and says who
// got it, and whether an agent of Long's at least sees that it exists.
func (o *onlyYouWorld) whoOpens(x *thing, level int, copies map[string][]string) (who []string, seen bool) {
	o.t.Helper()
	for _, a := range o.agents {
		if a.id == x.maker {
			continue
		}
		switch code, out := o.base.do(a.key, "GET", "/api/v1/artifacts/"+x.id+"?originals=true", nil); code {
		case http.StatusOK:
			who = append(who, a.name)
		case http.StatusForbidden:
			seen = true
		case http.StatusNotFound:
		default:
			who = append(who, fmt.Sprintf("%s, who gets %d %v", a.name, code, out))
		}
	}
	if !x.atLevel || level == spec.LevelEverything {
		who = append(who, o.whoOpensAsAPerson(x, copies)...)
	}
	return who, seen
}

// whoOpensAsAPerson asks people: it, a copy they were sent, and its pages.
func (o *onlyYouWorld) whoOpensAsAPerson(x *thing, copies map[string][]string) []string {
	o.t.Helper()
	who, people := slices.Clone(copies[x.name]), o.people
	if x.had != nil {
		people = append(slices.Clone(people), x.had)
	}
	for _, p := range people {
		if code, _ := p.do(p.owner, "GET", "/api/v1/threads/"+x.id, nil); code == http.StatusOK {
			who = append(who, "@"+p.handle)
		}
	}
	if code, _ := o.base.do("", "GET", "/api/v1/threads/"+x.id, nil); code == http.StatusOK {
		who = append(who, "somebody without an account")
	}
	for _, link := range x.links {
		if code, _ := publicPage(o.t, link); code == http.StatusOK {
			who = append(who, publicly)
		}
	}
	return who
}

// openCopies is, by title, who opens a copy they were sent.
func (o *onlyYouWorld) openCopies() map[string][]string {
	o.t.Helper()
	got := map[string][]string{}
	for _, p := range o.people {
		for _, it := range list(p.ok("GET", "/api/v1/shared?what=copy", nil), "items") {
			code, out := p.do(p.owner, "GET", "/api/v1/shared/"+str(it, "id"), nil)
			if code != http.StatusOK {
				continue
			}
			for _, x := range o.things {
				if strings.Contains(jsonText(out), jsonText(x.name)) {
					got[x.name] = append(got[x.name], "@"+p.handle+" with a copy")
				}
			}
		}
	}
	return got
}

// onlyYou is the ids the filter keeps.
func (o *onlyYouWorld) onlyYou(query string) []string {
	o.t.Helper()
	var ids []string
	page := o.long.ok("GET", "/api/v1/library?limit=200&originals=true&also=only_you"+query, nil)
	if str(page, "next") != "" {
		o.t.Fatal("more than one page")
	}
	for _, it := range list(page, "items") {
		ids = append(ids, str(it, "id"))
	}
	return ids
}

// answer is who opens a thing, whether an agent sees at least its title, and
// whether Long opens it.
type answer struct {
	who        []string
	seen, long bool
}

// askEverybody is whoOpens for each thing, several at a time.
func (o *onlyYouWorld) askEverybody(things []*thing, level int) []answer {
	o.t.Helper()
	var copies map[string][]string
	if level == spec.LevelEverything {
		copies = o.openCopies()
	}
	answers := make([]answer, len(things))
	var all sync.WaitGroup
	const atOnce = 16
	for first := range atOnce {
		all.Go(func() {
			for i := first; i < len(things); i += atOnce {
				x, a := things[i], &answers[i]
				a.who, a.seen = o.whoOpens(x, level, copies)
				code, _ := o.long.do(o.long.owner, "GET", "/api/v1/threads/"+x.id, nil)
				a.long = code == http.StatusOK
			}
		})
	}
	all.Wait()
	return answers
}

// wrong is what is not as it should be with a thing that Only you has or
// leaves out, or "".
func (x *thing) wrong(a answer, has bool) string {
	never := x.never()
	opens := "it opens for " + strings.Join(a.who, ", ")
	switch {
	case !x.theirs && a.long == x.deleted:
		return fmt.Sprintf("Long opens it: %v", a.long)
	case x.deleted && !x.goneFor(a.who):
		return "deleted, and " + opens
	case !has:
		if len(a.who) == 0 && !a.seen && !never {
			return "nobody else opens or sees it, and Only you leaves it out"
		}
	case len(a.who) > 0:
		return "Only you has it, and " + opens
	case never:
		return "Only you has it, and it was sent, deleted or isn't Long's, or an invitation or a link to it is open"
	case a.seen:
		return "Only you has it, and agents see its title"
	}
	return ""
}

// titleWrong is what is not as it should be with the row of a thing that lets
// no agent in: it says whether agents see the title, as they answered.
func titleWrong(row obj, a answer) string {
	access, _ := row["access"].(obj)
	if access == nil || access["mode"] != "only_you" || access["grants"] != 0.0 {
		return ""
	}
	if said, ok := access["title_only"].(bool); !ok || said != a.seen {
		return fmt.Sprintf("agents see its title: %v, and its row says %v", a.seen, access)
	}
	return ""
}

// never is whether Only you leaves a thing out whoever opens it now.
func (x *thing) never() bool { return x.theirs || x.deleted || x.sent || x.waits }

// goneFor is whether nobody opens a deleted thing, its pages aside if they stay.
func (x *thing) goneFor(who []string) bool {
	return len(who) == 0 || x.pageStays && slices.Equal(who, []string{publicly})
}

// check compares the filter with what everybody gets.
func (o *onlyYouWorld) check(level int) {
	o.t.Helper()
	all, usual := o.onlyYou("&archived=true"), o.onlyYou("")
	things := slices.DeleteFunc(slices.Clone(o.things), func(x *thing) bool { return !x.atLevel && level < spec.LevelEverything })
	rows := o.long.library("&limit=200").rows
	maps.Copy(rows, o.long.library("&limit=200&archived=true").rows)
	kept := 0
	for i, a := range o.askEverybody(things, level) {
		x := things[i]
		if wrong := titleWrong(rows[x.id], a); wrong != "" {
			o.t.Errorf("level %d: %q: %s", level, x.name, wrong)
		}
		for _, name := range a.who {
			o.opened[name] = true
		}
		has := slices.Contains(all, x.id)
		if has {
			kept++
		}
		if wrong := x.wrong(a, has); wrong != "" {
			o.t.Errorf("level %d: %q: %s", level, x.name, wrong)
		}
		if slices.Contains(usual, x.id) != (has && !x.archived) {
			o.t.Errorf("level %d: %q: Only you without archived ones is wrong about it", level, x.name)
		}
	}
	if kept < 10 || len(things)-kept < 10 {
		o.t.Errorf("level %d: Only you has %d of %d: the world proves little", level, kept, len(things))
	}
}

func TestOnlyYouIsWhatNobodyElseOpens(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		o := openOnlyYouWorld(w)
		o.everyAccess()
		o.everyGrant()
		o.everyPerson()
		o.everyCopy()
		o.everyEnd()
		o.fromMai()
		for level := spec.LevelOwnWork; level <= spec.LevelEverything; level++ {
			w.long.setLevel(level)
			o.check(level)
		}
		for _, name := range []string{o.agents[0].name, o.agents[1].name, o.agents[2].name, o.agents[3].name, o.agents[4].name,
			"@mai", "@lan", "@mai with a copy", "@lan with a copy", publicly} {
			if !o.opened[name] {
				t.Errorf("%s opened nothing: asking them proves nothing", name)
			}
		}
	})
}

// What the first page of a library says of agents, and what the filters by
// agent and Only you give, is of that account alone: somebody else's artifact
// one may open brings neither its agent nor who can see it. An agent's own
// lists don't know the filters.
func TestTheNewFiltersTellNobodyMore(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		o := openOnlyYouWorld(w)
		long, mai := w.long, w.mai
		codex, hermes := o.agents[2], o.agents[4]
		his, hers := long.make(codex.agent, "Made by Long's codex").thread, mai.make(hermes.agent, "Made by Mai's hermes").thread
		long.lets(mai, his, "edit")
		mai.lets(long, hers, "view")
		long.filtersKeepToTheirOwn("codex", "hermes", his, hers)
		mai.filtersKeepToTheirOwn("hermes", "codex", hers, his)
		for _, a := range o.agents {
			o.listsKnowNoFilter(a)
		}
	})
}

// filtersKeepToTheirOwn checks the library of a person whose agent made own
// and who may open shared, which somebody else's agent made.
func (p *person) filtersKeepToTheirOwn(agent, others, own, shared string) {
	p.t.Helper()
	private, _, _ := p.newNote("Private of @"+p.handle, obj{"only_you": true})
	usual := p.library("")
	if got := jsonText(usual.counts["agents"]); got != jsonText([]string{agent}) {
		p.t.Errorf("@%s's library names the agents %s", p.handle, got)
	}
	if usual.rows[shared] == nil || usual.rows[shared]["access"] != nil {
		p.t.Errorf("@%s's row of what is shared: %v", p.handle, usual.rows[shared])
	}
	for query, want := range map[string][]string{
		"&agent=" + agent: {own}, "&agent=" + others: {}, "&also=only_you": {private},
		"&also=only_you&who=shared": {}, "&agent=" + others + "&who=shared": {},
	} {
		got := p.library(query)
		if len(got.rows) != len(want) || got.matching != float64(len(want)) {
			p.t.Errorf("@%s with %s: %v, want %v", p.handle, query, got.rows, want)
		}
		for _, id := range want {
			if !reflect.DeepEqual(got.rows[id], usual.rows[id]) {
				p.t.Errorf("@%s with %s: the row is %v, before %v", p.handle, query, got.rows[id], usual.rows[id])
			}
		}
		if !reflect.DeepEqual(got.counts, usual.counts) {
			p.t.Errorf("@%s with %s: the counts are %v, before %v", p.handle, query, got.counts, usual.counts)
		}
	}
}

// listsKnowNoFilter checks that an agent's lists are the same with the filters,
// and that it doesn't get the library.
func (o *onlyYouWorld) listsKnowNoFilter(a asker) {
	o.t.Helper()
	for _, path := range []string{"/api/v1/artifacts?originals=true", "/api/v1/threads?originals=true"} {
		before, after := o.base.must(a.key, "GET", path, nil), o.base.must(a.key, "GET", path+"&agent=codex&also=only_you", nil)
		if !reflect.DeepEqual(before, after) || before["agents"] != nil || before["counts"] != nil {
			o.t.Errorf("%s asks %s: %v, with the filters %v", a.name, path, before, after)
		}
	}
	if code, _ := o.base.do(a.key, "GET", "/api/v1/library?also=only_you", nil); code < 400 {
		o.t.Errorf("%s gets the library: %d", a.name, code)
	}
}

// shelf is a page of somebody's library: its rows by id, how many match the
// filter, and the counts that don't follow the filter.
type shelf struct {
	rows     map[string]obj
	matching any
	counts   obj
}

func (p *person) library(query string) shelf {
	p.t.Helper()
	page := p.ok("GET", "/api/v1/library?originals=true"+query, nil)
	got := shelf{rows: map[string]obj{}}
	got.counts, _ = page["counts"].(obj)
	got.matching = got.counts["matching"]
	for _, c := range append(list(got.counts, "authors"), list(got.counts, "clients")...) {
		delete(c, "matching")
	}
	delete(got.counts, "matching")
	for _, it := range list(page, "items") {
		got.rows[str(it, "id")] = it
	}
	return got
}
