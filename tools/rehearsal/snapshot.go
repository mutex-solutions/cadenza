package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// answers is everything people, agents and strangers see, by who asked what.
type answers struct {
	mu   sync.Mutex
	seen map[string][]byte
}

// pages a person opens in Settings, the library and the rest of the app.
var pages = []string{
	"/me", "/people", "/shared", "/drafts", "/settings-sync/appearance", "/settings-sync/notifications", "/notifications/settings", "/retention",
	"/access", "/access-requests", "/grants", "/mutes", "/machines", "/sessions", "/share-hosts", "/host-keys", "/publish-requests", "/devices",
	"/notifications", "/trusted-devices", "/templates", "/auth/passkeys", "/auth/devices", "/auth/log", "/auth/settings", "/account/usage", "/threads",
	"/server/mode", "/accounts", "/invites", "/reports", "/admin/reports", "/admin/log", "/admin/status", "/events?after=0", "/push/config",
}

// views are the library's filters and some searches.
var views = []string{"", "archived=true", "also=archived", "need=true", "star=true", "who=yours", "who=agents", "who=shared", "also=public", "also=readable",
	"also=approved", "q=" + url.QueryEscape("kế hoạch"), "q=checkout", "q=" + url.QueryEscape("リリース"), "q=codex"}

const (
	probes   = 25 // of other people's artifacts, per person and agent
	pageSize = 200
)

func (a *answers) keep(who, path string, status int, body []byte) {
	if status != 200 {
		var out obj
		_ = json.Unmarshal(body, &out)
		body = fmt.Appendf(nil, `{"status":%d,"kind":%q}`, status, out.sub("error").str("kind"))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.seen[who+" "+path] = body
}

func (a *answers) get(ctx context.Context, r *run, who, token, path string) []byte {
	status, body, err := r.call(ctx, token, "GET", path, nil)
	if r.report.failed(err, "GET "+namelessPath(path)) {
		return nil
	}
	a.keep(who, path, status, body)
	return body
}

// look reads all that anybody can see.
func (r *run) look(ctx context.Context) map[string][]byte {
	a := &answers{seen: map[string][]byte{}}
	// Opening a copy is seen by its sender, so all are opened before anybody looks.
	for _, p := range r.people {
		for _, id := range fields(a.get(ctx, r, p.key, p.token, "/shared"), "items") {
			a.get(ctx, r, p.key, p.token, "/shared/"+id)
		}
	}
	for i, p := range r.people {
		a.person(ctx, r, p, r.people[(i+1)%len(r.people)])
	}
	for i, l := range r.links {
		status, body := r.get(ctx, l.url)
		a.keep("anyone", fmt.Sprintf("public page %d", i), 200, fmt.Appendf(nil, `{"status":%d,"shows its text":%t}`, status, strings.Contains(string(body), l.text)))
	}
	a.lookAtNotes(ctx, r)
	a.get(ctx, r, "anyone", "", "/version")
	a.get(ctx, r, "anyone", "", "/auth/methods")
	for _, l := range leaks(a.seen, r.people) {
		r.report.problem("words nobody but their writer had are read by %s", l)
	}
	return a.seen
}

func (a *answers) person(ctx context.Context, r *run, p, other *person) {
	each(len(pages), func(i int) { a.get(ctx, r, p.key, p.token, pages[i]) })
	ids := a.library(ctx, r, p)
	hashes := &hashSet{}
	each(len(ids), func(i int) {
		hashes.find(a.get(ctx, r, p.key, p.token, "/threads/"+ids[i]))
		a.get(ctx, r, p.key, p.token, "/artifacts/"+ids[i]+"/access")
		a.get(ctx, r, p.key, p.token, "/artifacts/"+ids[i]+"/copies")
	})
	for _, d := range fields(a.seen[p.key+" /drafts"], "drafts") {
		hashes.find(a.get(ctx, r, p.key, p.token, "/drafts/"+d))
	}
	for _, id := range fields(a.seen[p.key+" /shared"], "items") {
		a.get(ctx, r, p.key, p.token, "/shared/"+id)
	}
	all := hashes.sorted()
	each(len(all), func(i int) { a.file(ctx, r, p, all[i]) })
	// What belongs to somebody else must stay as closed as it was.
	each(min(probes, len(other.made)), func(i int) {
		for _, path := range []string{"/threads/%s", "/artifacts/%s/access", "/artifacts/%s/copies"} {
			a.get(ctx, r, p.key+" probing "+other.key, p.token, fmt.Sprintf(path, other.made[i*len(other.made)/probes]))
		}
	})
	each(len(p.agents), func(i int) { a.agent(ctx, r, p.agents[i], other) })
}

// library reads every page of every view and returns the artifacts in them.
func (a *answers) library(ctx context.Context, r *run, p *person) []string {
	var mu sync.Mutex
	found := map[string]bool{}
	each(len(views), func(i int) {
		cursor, search := "", strings.HasPrefix(views[i], "q=")
		var results [][]byte
		if search {
			defer func() { a.keep(p.key, "/library?"+views[i]+" every page", 200, mergePages(results)) }()
		}
		for page := 1; ; page++ {
			q := fmt.Sprintf("/library?%s&limit=%d&cursor=%s", views[i], pageSize, url.QueryEscape(cursor))
			status, body, err := r.call(ctx, p.token, "GET", q, nil)
			if r.report.failed(err, "GET /library") {
				return
			}
			if search && status == 200 {
				results = append(results, body)
			} else {
				a.keep(p.key, fmt.Sprintf("/library?%s page %d", views[i], page), status, body)
			}
			mu.Lock()
			for _, id := range fields(body, "items") {
				found[id] = true
			}
			mu.Unlock()
			var out obj
			if json.Unmarshal(body, &out) != nil || out.str("next") == "" {
				return
			}
			cursor = out.str("next")
		}
	})
	var ids []string
	for id := range found {
		if !strings.HasPrefix(id, "c_") { // a copy from somebody else: read under Shared
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// agent is what one session may list, read and has waiting. Reading marks
// nothing as picked up; only an acknowledgement does.
func (a *answers) agent(ctx context.Context, r *run, s *agent, other *person) {
	who := "an agent of " + s.owner.key
	key := func(path string) string { return s.id + " " + path }
	get := func(path string) []byte {
		status, body, err := r.call(ctx, s.key, "GET", path, nil)
		if !r.report.failed(err, "GET "+namelessPath(path)) {
			a.keep(who, key(path), status, body)
			id, _ := strings.CutPrefix(path, "/artifacts/")
			if mayEditOthersWork(body, s.id) && !r.editing[s.id+" "+id] {
				r.report.problem("%s may edit an artifact it did not make, though nobody allowed it", who)
			}
		}
		return body
	}
	get("/responses")
	get("/hosts")
	get("/threads")
	listed := listedForSure(get("/artifacts"))
	for i := range min(probes, len(listed)) {
		get("/artifacts/" + listed[i*len(listed)/probes%len(listed)])
	}
	for i := range min(probes, len(s.owner.made)) {
		get("/artifacts/" + s.owner.made[i*len(s.owner.made)/probes])
	}
	for i := range min(probes/5, len(other.made)) {
		get("/artifacts/" + other.made[i])
	}
}

// listedForSure are the ids of an agent's list, sorted, without those as old as
// its last one: where the list is cut between artifacts of one moment, another
// version may list others of them (cutAtATie).
func listedForSure(body []byte) []string {
	var out obj
	if json.Unmarshal(body, &out) != nil {
		return nil
	}
	items := out.list("artifacts")
	var ids []string
	for _, it := range items {
		if it["updated_at"] != items[len(items)-1]["updated_at"] {
			ids = append(ids, it.str("id"))
		}
	}
	slices.Sort(ids)
	return ids
}

// mayEditOthersWork reads an artifact as an agent gets it. Only its maker
// may edit it, and an agent the owner lets.
func mayEditOthersWork(body []byte, session string) bool {
	var out obj
	if json.Unmarshal(body, &out) != nil || out["can_edit"] != true {
		return false
	}
	posts := out.list("posts")
	return len(posts) == 0 || posts[0].sub("made_by").str("session_id") != session
}

// file downloads a file and checks its bytes.
func (a *answers) file(ctx context.Context, r *run, p *person, hash string) {
	status, body, err := r.call(ctx, p.token, "GET", "/files/"+hash, nil)
	if r.report.failed(err, "GET /files") {
		return
	}
	var out obj
	if status != 200 || json.Unmarshal(body, &out) != nil {
		a.keep(p.key, "file "+hash, status, body)
		return
	}
	status, body = r.get(ctx, out.str("url"))
	sum := sha256.Sum256(body)
	a.keep(p.key, "file "+hash, 200, fmt.Appendf(nil, `{"status":%d,"right bytes":%t}`, status, hex.EncodeToString(sum[:]) == hash))
}

// fields are the ids of an answer's list.
func fields(body []byte, list string) []string {
	var out obj
	if json.Unmarshal(body, &out) != nil {
		return nil
	}
	var ids []string
	for _, it := range out.list(list) {
		if id := it.str("id"); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

var hashField = regexp.MustCompile(`"sha256":\s*"([0-9a-f]{64})"`)

type hashSet struct {
	mu   sync.Mutex
	seen map[string]bool
}

func (h *hashSet) find(body []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.seen == nil {
		h.seen = map[string]bool{}
	}
	for _, m := range hashField.FindAllSubmatch(body, -1) {
		h.seen[string(m[1])] = true
	}
}

func (h *hashSet) sorted() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]string, 0, len(h.seen))
	for s := range h.seen {
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}
