package e2e

// Long's library for the test of the filter Only you: something of every kind
// and every way it can be seen, and everybody who may ask for it.

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// thing is one artifact in Long's library, named after how it can be seen.
type thing struct {
	name, id string
	maker    string   // the session that made it, for an agent's work
	links    []string // its public pages
	// sent: a copy went out that Long didn't take back. The filter leaves it
	// out also when nobody has it yet, or when who got it doesn't want it:
	// Long isn't told that.
	sent bool
	// waits: an invitation or a link to it is open, so somebody can still let
	// themselves in. Long isn't told of a decline, so that one waits as well.
	waits bool
	// theirs: somebody else's, in Long's library because they shared it.
	theirs            bool
	archived, deleted bool
	// pageStays: deleting an artifact leaves its pages, unless Long also
	// removes the copies.
	pageStays bool
	// atLevel: the access level may decide which agents open it, so they ask at
	// each. For the rest everybody asks once, at Everything.
	atLevel bool
	had     *person // who had it and is gone since; asks beside everybody else
}

// publicly is who opens a public page.
const publicly = "anybody with the page's address"

// asker is an agent session that asks for artifacts.
type asker struct {
	agent
	name string
}

// onlyYouWorld is Long's library with something of every kind and every way it
// can be seen, and everybody who may ask for it.
type onlyYouWorld struct {
	*town
	here   string            // where copies and pages go
	at     map[string]string // the keys of Long's computers
	ids    map[string]string // and their ids
	agents []asker
	people []*person // Mai and Lan
	gone   []*person // who won't be in for long
	things []*thing
	made   int
	// opened is everybody who opened something: who never does proves nothing.
	opened map[string]bool
}

// openOnlyYouWorld opens it with two sessions of one agent and another agent
// on Long's first computer, one agent on his second, the people he shares
// with, and an agent of Mai's that reads whatever she lets it.
func openOnlyYouWorld(w *town) *onlyYouWorld {
	w.t.Helper()
	o := &onlyYouWorld{town: w, at: map[string]string{}, ids: map[string]string{}, opened: map[string]bool{},
		here: str(w.long.ok("POST", "/api/v1/share-hosts/here", nil), "id")}
	for _, name := range []string{"first", "second", "removed"} {
		o.at[name] = w.long.pair(name)
	}
	for _, m := range list(w.long.ok("GET", "/api/v1/machines", nil), "machines") {
		o.ids[str(m, "name")] = str(m, "id")
	}
	w.mai.setLevel(spec.LevelEverything)
	o.agents = []asker{
		o.asker(o.at["first"], "claude-code", "the agent that makes things"),
		o.asker(o.at["first"], "claude-code", "another session of that agent"),
		o.asker(o.at["first"], "codex", "another agent on that computer"),
		o.asker(o.at["second"], "claude-code", "an agent on another computer"),
		o.asker(w.mai.pair("hers"), "hermes", "Mai's agent"),
	}
	for _, handle := range []string{"lan", "khoa", "bao", "chi", "dao"} { // without a computer
		in := *w.base
		in.owner = w.signIn(handle + "@acme.dev")
		p := &person{system: &in, handle: handle}
		p.ok("POST", "/api/v1/people", obj{"handle": handle, "name": strings.ToUpper(handle[:1]) + handle[1:]})
		o.gone = append(o.gone, p)
	}
	o.people, o.gone = []*person{w.mai, o.gone[0]}, o.gone[1:]
	return o
}

// asker starts a session of an agent on the computer with this key.
func (o *onlyYouWorld) asker(computer, kind, name string) asker {
	o.t.Helper()
	out := o.base.must(computer, "POST", "/api/v1/sessions", obj{"agent": kind, "agent_session_id": strings.ReplaceAll(name, " ", "-")})
	return asker{agent{key: str(out, "session_key"), id: str(out, "session_id")}, name}
}

// add makes one thing of a kind, seen as access says.
func (o *onlyYouWorld) add(kind, how string, access obj) *thing {
	o.t.Helper()
	o.made++
	x := &thing{name: kind + ", " + how}
	upload := func(name string) any { return o.long.uploadAs(o.long.owner, name, []byte(x.name)) }
	in := obj{"title": x.name, "retry_id": fmt.Sprintf("only-%d", o.made)}
	switch kind {
	case "note":
		x.id, _, _ = o.long.newNote(x.name, obj{"only_you": false})
	case "upload":
		in["files"] = []any{upload("plan.html")}
		x.id = str(o.long.ok("POST", "/api/v1/artifacts/uploads", in), "artifact_id")
	case "page from a template":
		in["template"], in["data"], in["rule"] = "note", obj{"body": "Hello"}, spec.RuleFollow
		x.id = str(o.long.ok("POST", "/api/v1/artifacts/pages", in), "artifact_id")
	case "drawing":
		scene := o.long.uploadTyped(o.long.owner, "map.excalidraw", "application/octet-stream", []byte(`{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"One"}]}`))
		png, svg := o.long.uploadTyped(o.long.owner, "map.png", "image/png", []byte("pixels")), o.long.uploadTyped(o.long.owner, "map.svg", "application/octet-stream", []byte("<svg/>"))
		in["file"], in["png"], in["svg"], in["svg_dark"], in["box"] = scene, png, svg, svg, []float64{0, 0, 120, 120}
		x.id = str(o.long.ok("POST", "/api/v1/artifacts/drawings", in), "artifact_id")
	case "agent's work":
		x.maker = o.agents[0].id
		x.id = o.long.make(o.agents[0].agent, x.name).thread
	case "agent's work from a template":
		x.maker = o.agents[0].id
		in["new_thread"], in["attachments"] = true, []obj{{"template": "note", "data": obj{"body": "Hello"}}}
		x.id = str(o.long.must(o.agents[0].key, "POST", "/api/v1/posts", in), "thread")
	default:
		o.t.Fatalf("no kind %q", kind)
	}
	o.long.ok("POST", "/api/v1/artifacts/"+x.id+"/access", access)
	o.things = append(o.things, x)
	return x
}

// closed makes a note and an agent's work that nobody else can open, and has
// change do the same to both: only that can let somebody in.
func (o *onlyYouWorld) closed(how string, change func(x *thing, path string)) {
	o.t.Helper()
	o.closedOf("note", how, change)
	o.closedOf("agent's work", how, change)
}

// closedOf is closed for one kind: only a note can be attached or unpublished.
func (o *onlyYouWorld) closedOf(kind, how string, change func(x *thing, path string)) {
	o.t.Helper()
	x := o.add(kind, how, obj{"rule": spec.RuleOwnerOnly, "hidden": true})
	change(x, "/api/v1/artifacts/"+x.id)
}

// everyAccess makes each kind with each choice Long has for who can read it.
// The kinds that are a note or an agent's work underneath get the choices that
// let no agent in by themselves.
func (o *onlyYouWorld) everyAccess() {
	o.t.Helper()
	closed := map[string]obj{
		"follows the level": {"rule": spec.RuleFollow},
		"Only you":          {"rule": spec.RuleOwnerOnly},
	}
	open := map[string]obj{
		"the second computer": {"rule": spec.RuleMachine, "machine_id": o.ids["second"]},
		"all agents":          {"rule": spec.RuleAllAgents},
	}
	each := func(kinds []string, choices map[string]obj) {
		for _, kind := range kinds {
			for how, access := range choices {
				for _, hidden := range []bool{false, true} {
					access["hidden"] = hidden
					o.add(kind, fmt.Sprintf("%s, hidden %v", how, hidden), access).atLevel = true
				}
			}
		}
	}
	each([]string{"note", "upload", "agent's work", "page from a template", "drawing", "agent's work from a template"}, closed)
	each([]string{"note", "upload", "agent's work"}, open)
}

// everyGrant lets agents in one by one, and takes that back in every way.
func (o *onlyYouWorld) everyGrant() {
	o.t.Helper()
	long := o.long
	gone, ended := o.asker(o.at["removed"], "codex", "on the removed computer"), o.asker(o.at["first"], "claude-code", "ended")
	allow := func(scope, subject string) func(*thing, string) {
		return func(x *thing, _ string) {
			long.ok("POST", "/api/v1/grants", obj{"artifact_id": x.id, "scope": scope, "subject_id": subject})
		}
	}
	o.closed("one session allowed", allow(spec.ScopeSession, o.agents[1].id))
	o.closed("one agent allowed", allow(spec.ScopeSession, o.agents[2].id))
	o.closed("one computer allowed", allow(spec.ScopeMachine, o.ids["second"]))
	o.closed("allowed and taken back", func(x *thing, _ string) {
		g := long.ok("POST", "/api/v1/grants", obj{"artifact_id": x.id, "scope": spec.ScopeMachine, "subject_id": o.ids["second"]})
		long.ok("DELETE", "/api/v1/grants/"+str(g, "grant"), nil)
	})
	for how, undo := range map[string]bool{"asked for and allowed": false, "asked for, allowed and undone": true} {
		o.closed(how, func(x *thing, path string) {
			long.ok("POST", path+"/access", obj{"rule": spec.RuleOwnerOnly}) // an agent asks for what it sees
			long.must(o.agents[2].key, "POST", path+"/request", obj{"reason": "to compare"})
			request := "/api/v1/access-requests/" + long.openRequest(x.id)
			long.ok("POST", request+"/decide", obj{"decision": spec.DecisionAllowSession})
			if undo {
				long.ok("POST", request+"/undo", nil)
			}
			long.ok("POST", path+"/access", obj{"rule": spec.RuleOwnerOnly, "hidden": true})
		})
	}
	o.closedOf("agent's work", "allowed to edit, edited and taken back", func(x *thing, _ string) {
		grant := long.allowEdit(o.agents[2].agent, x.id)
		if code, out := long.version(o.agents[2].agent, x.id, x.name, 1); code >= 300 {
			o.t.Fatalf("edit: %d %v", code, out)
		}
		long.ok("DELETE", "/api/v1/grants/"+grant, nil)
	})
	reply := long.make(o.agents[0].agent, "What answers are about")
	o.closedOf("note", "attached to an answer", func(x *thing, _ string) {
		long.ok("POST", "/api/v1/replies", obj{"post_id": reply.post, "kind": "note", "text": "Look at this.", "artifacts": []string{x.id}})
	})

	o.closed("a session that ended was allowed", allow(spec.ScopeSession, ended.id))
	long.must(ended.key, "DELETE", "/api/v1/session", nil)
	o.closed("a removed computer was allowed", allow(spec.ScopeMachine, o.ids["removed"]))
	o.closed("a session on a removed computer was allowed", allow(spec.ScopeSession, gone.id))
	o.closed("the rule names a removed computer", func(_ *thing, path string) {
		long.ok("POST", path+"/access", obj{"rule": spec.RuleMachine, "machine_id": o.ids["removed"], "hidden": true})
	})
	long.ok("DELETE", "/api/v1/machines/"+o.ids["removed"], nil)
}

// everyPerson lets people in, and out again in every way.
func (o *onlyYouWorld) everyPerson() {
	o.t.Helper()
	long, mai, lan := o.long, o.people[0], o.people[1]
	link := func(path string, onePerson bool) (address, id string) {
		l := long.ok("POST", path+"/links", obj{"role": "view", "one_person": onePerson, "send_id": "press-0001"})
		return str(l, "address"), "/api/v1/share-links/" + str(l, "id")
	}
	use := func(address string) { lan.ok("POST", "/api/v1/share-links/accept", obj{"token": address}) }
	invite := func(x *thing, path, to string) (person string) {
		x.waits = true
		got, _ := long.ok("POST", path+"/people", obj{"to": to, "role": "view"})["with"].(obj)
		if of, ok := got["person"].(obj); ok {
			return path + "/people/" + str(of, "id")
		}
		return path + "/people/" + str(got, "link_id")
	}
	o.closed("Mai can view", func(x *thing, _ string) { long.lets(mai, x.id, "view") })
	o.closed("Mai can edit", func(x *thing, _ string) { long.lets(mai, x.id, "edit") })
	o.closed("all agents, and Mai can view", func(x *thing, path string) {
		long.ok("POST", path+"/access", obj{"rule": spec.RuleAllAgents})
		long.lets(mai, x.id, "view")
	})
	o.closed("Mai is invited", func(x *thing, path string) { invite(x, path, "@mai") })
	o.closed("Mai declined", func(x *thing, path string) {
		invite(x, path, "@mai")
		mai.ok("POST", "/api/v1/shared/"+x.id+"/decide", obj{"decision": "decline"})
	})
	o.closed("an address is invited", func(x *thing, path string) { invite(x, path, "nobody@acme.dev") })
	for how, to := range map[string]string{"Mai": "@mai", "an address": "nobody@acme.dev"} {
		o.closed(how+" was invited, taken back", func(x *thing, path string) {
			long.ok("POST", invite(x, path, to), obj{"removed": true})
			x.waits = false
		})
	}
	o.closed("Mai left", func(x *thing, _ string) {
		long.lets(mai, x.id, "edit")
		mai.ok("DELETE", "/api/v1/shared-artifacts/"+x.id, nil)
	})
	o.closed("Mai was removed", func(x *thing, _ string) {
		long.lets(mai, x.id, "edit")
		long.ok("POST", long.on(x.id, mai), obj{"removed": true})
	})
	o.closed("a link nobody used", func(x *thing, path string) {
		link(path, false)
		x.waits = true
	})
	o.closed("a link that is off", func(_ *thing, path string) {
		_, id := link(path, false)
		long.ok("POST", id, obj{"on": false})
	})
	o.closed("a link that was deleted", func(_ *thing, path string) {
		_, id := link(path, false)
		long.ok("DELETE", id, nil)
	})
	o.closed("Lan came by a link", func(x *thing, path string) {
		address, _ := link(path, false)
		use(address)
		x.waits = true
	})
	o.closed("a link for one person, used by Lan, who was removed", func(x *thing, path string) {
		address, _ := link(path, true)
		use(address)
		long.ok("POST", long.on(x.id, lan), obj{"removed": true})
	})
	o.closedOf("note", "Mai can view, taken back from agents", func(x *thing, path string) {
		long.lets(mai, x.id, "view")
		long.ok("POST", path+"/unpublish", nil)
	})
	o.everyoneWhoIsGone()
}

// everyoneWhoIsGone lets people in who then block, are blocked, are suspended
// or delete their account.
func (o *onlyYouWorld) everyoneWhoIsGone() {
	o.t.Helper()
	long, khoa, bao, chi, dao := o.long, o.gone[0], o.gone[1], o.gone[2], o.gone[3]
	last := func() string { return o.things[len(o.things)-1].id }
	let := func(p *person, role string) func(*thing, string) {
		return func(x *thing, _ string) {
			long.lets(p, x.id, role)
			p.opens(x.id)
			x.had = p
		}
	}
	o.closedOf("note", "Khoa blocked Long", let(khoa, "view"))
	owner, _ := khoa.sharing(last())["owner"].(obj)
	khoa.ok("POST", "/api/v1/people/"+str(owner, "id")+"/block", nil)
	o.closedOf("note", "Long blocked Bao", let(bao, "view"))
	long.ok("POST", "/api/v1/people/"+idIn(long.on(last(), bao))+"/block", nil)
	o.closedOf("note", "Chi is suspended", let(chi, "view"))
	long.ok("POST", "/api/v1/accounts/"+idIn(long.on(last(), chi))+"/suspend", obj{"suspended": true})
	o.closedOf("note", "Dao deleted the account", let(dao, "edit"))
	dao.ok("POST", "/api/v1/account/delete", obj{"confirm": "dao@acme.dev"})
}

// everyCopy publishes pages and sends copies, and takes them back.
func (o *onlyYouWorld) everyCopy() {
	o.t.Helper()
	long, mai, lan := o.long, o.people[0], o.people[1]
	publish := func(x *thing, path string) (copyPath string) {
		page := long.ok("POST", path+"/copies", obj{"host_id": o.here, "send_id": "press-0001"})
		x.links = append(x.links, str(page, "link"))
		return "/api/v1/copies/" + str(page, "id")
	}
	send := func(x *thing, path string) (copyPath, received string) {
		c := long.ok("POST", path+"/send", obj{"to": "@mai", "send_id": "press-0002"})
		x.sent = true
		return "/api/v1/copies/" + str(c, "id"), o.received(mai, x.name)
	}
	accept := func(id string) { mai.ok("POST", "/api/v1/shared/"+id+"/decide", obj{"decision": "once"}) }
	copyLink := func(x *thing, path string) (copyPath, slug string) {
		c := long.ok("POST", path+"/copy-links", obj{"host_id": o.here, "send_id": "press-0003"})
		x.sent = true
		return "/api/v1/copies/" + str(c, "id"), str(c, "link")
	}
	o.closed("a public page", func(x *thing, path string) { publish(x, path) })
	o.closed("a public page that is off", func(x *thing, path string) { long.ok("POST", publish(x, path), obj{"on": false}) })
	o.closed("a public page that was removed", func(x *thing, path string) { long.ok("DELETE", publish(x, path), nil) })
	o.closedOf("note", "a public page, then unpublished", func(x *thing, path string) {
		publish(x, path)
		long.ok("POST", path+"/unpublish", nil)
	})
	o.closedOf("note", "a public page that stayed when it was unpublished", func(x *thing, path string) {
		publish(x, path)
		long.ok("POST", path+"/unpublish", obj{"keep_pages": true})
	})
	o.closed("a copy sent", func(x *thing, path string) { send(x, path) })
	o.closed("a copy sent and accepted", func(x *thing, path string) {
		_, id := send(x, path)
		accept(id)
	})
	o.closed("a copy sent and declined", func(x *thing, path string) {
		_, id := send(x, path)
		mai.ok("POST", "/api/v1/shared/"+id+"/decide", obj{"decision": "decline"})
	})
	o.closed("a copy taken back", func(x *thing, path string) {
		sent, id := send(x, path)
		accept(id)
		long.ok("DELETE", sent, nil)
		x.sent = false
	})
	o.closed("a copy by link nobody took", func(x *thing, path string) { copyLink(x, path) })
	o.closed("a copy by link that Lan took", func(x *thing, path string) {
		_, slug := copyLink(x, path)
		lan.ok("POST", "/api/v1/copy-links/accept", obj{"slug": slug})
	})
	o.closed("a copy that Mai removed", func(x *thing, path string) {
		_, id := send(x, path)
		accept(id)
		mai.ok("DELETE", "/api/v1/shared/"+id, nil)
	})
	o.closed("a copy by link, taken back", func(x *thing, path string) {
		sent, slug := copyLink(x, path)
		lan.ok("POST", "/api/v1/copy-links/accept", obj{"slug": slug})
		long.ok("DELETE", sent, nil)
		x.sent = false
	})
}

// received is the id of the copy with this title that somebody was sent.
func (o *onlyYouWorld) received(p *person, title string) string {
	o.t.Helper()
	for _, it := range list(p.ok("GET", "/api/v1/shared?what=copy", nil), "items") {
		id := str(it, "id")
		// A request says its title only when asked.
		if code, out := p.do(p.owner, "GET", "/api/v1/shared/"+id+"/title", nil); code == http.StatusOK && str(out, "title") == title || str(it, "title") == title {
			return id
		}
	}
	o.t.Fatalf("@%s has no copy of %q", p.handle, title)
	return ""
}

// everyEnd archives, unpublishes and deletes, and undoes it.
func (o *onlyYouWorld) everyEnd() {
	o.t.Helper()
	long, mai := o.long, o.people[0]
	archive := func(x *thing, _ string) {
		long.ok("POST", "/api/v1/threads/"+x.id+"/status", obj{"status": "archived"})
		x.archived = true
	}
	remove := func(x *thing, path string) {
		long.ok("DELETE", path, nil)
		x.deleted = true
	}
	open := func(path string) { long.ok("POST", path+"/access", obj{"rule": spec.RuleAllAgents}) }
	o.closed("archived", archive)
	o.closed("all agents, archived", func(x *thing, path string) { open(path); archive(x, path) })
	o.closedOf("note", "all agents, unpublished", func(_ *thing, path string) { open(path); long.ok("POST", path+"/unpublish", nil) })
	o.closedOf("note", "all agents, published again", func(_ *thing, path string) {
		open(path)
		long.ok("POST", path+"/unpublish", nil)
		long.ok("POST", path+"/publish", nil)
	})
	o.closed("deleted", remove)
	shared := func(x *thing, path string) {
		open(path)
		long.lets(mai, x.id, "edit")
		x.links = []string{str(long.ok("POST", path+"/copies", obj{"host_id": o.here, "send_id": "press-0001"}), "link")}
	}
	o.closed("open to everybody, deleted", func(x *thing, path string) {
		shared(x, path)
		remove(x, path)
		x.pageStays = true
	})
	o.closed("open to everybody, deleted with its copies", func(x *thing, path string) {
		shared(x, path)
		long.ok("POST", path+"/delete-with-copies", nil)
		x.deleted = true
	})
	o.closed("open to people, deleted and brought back", func(x *thing, path string) {
		open(path)
		long.lets(mai, x.id, "edit")
		remove(x, path)
		long.ok("POST", path+"/restore", nil)
		long.ok("POST", path+"/access", obj{"rule": spec.RuleOwnerOnly, "hidden": true})
		x.deleted = false
	})
}

// fromMai puts two things of Mai's into Long's library: a copy and the
// artifact itself. A third he took out again.
func (o *onlyYouWorld) fromMai() {
	o.t.Helper()
	long, mai := o.long, o.people[0]
	mai.lets(long, mai.note("Mai's own"), "view")
	for _, title := range []string{"Mai's copy", "Mai's copy that Long removed"} {
		mai.ok("POST", "/api/v1/artifacts/"+mai.note(title)+"/send", obj{"to": "@long", "send_id": "press-0001"})
		id := o.received(long, title)
		long.ok("POST", "/api/v1/shared/"+id+"/decide", obj{"decision": "once"})
		if title != "Mai's copy" {
			long.ok("DELETE", "/api/v1/shared/"+id, nil)
		}
	}
	for _, it := range list(long.ok("GET", "/api/v1/library?who=shared&originals=true", nil), "items") {
		o.things = append(o.things, &thing{name: str(it, "title"), id: str(it, "id"), theirs: true})
	}
}
