package main

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// Canvases as an upgrade to notes meets them (v0.3.7: a canvas saves itself).
// Each has its own words in the text nobody but its writer has seen: they
// must stay there until the writer goes on.

// noteKind is one state of a canvas on the old server.
type noteKind struct {
	name     string
	versions int  // published
	draft    bool // with changes nobody has seen
	cleared  bool // the change is that the text is gone
	aside    bool // and another draft of the same canvas beside it
	edit     bool // an agent may edit it
	behind   bool // and added a version after the draft was begun
	sent     bool // a copy goes to another person
	link     bool // a public link
	follows  bool // the copy or the link keeps up to date
	archived bool
	onlyYou  bool
}

var noteKinds = []noteKind{
	{name: "chưa đăng bao giờ", draft: true},
	{name: "đang sửa", versions: 2, draft: true},
	{name: "không có bản nháp", versions: 2, edit: true},
	{name: "trợ lý được sửa", versions: 1, draft: true, edit: true},
	{name: "trợ lý đã sửa sau", versions: 1, draft: true, edit: true, behind: true},
	{name: "liên kết tự cập nhật", versions: 1, draft: true, link: true, follows: true},
	{name: "liên kết đứng yên", versions: 1, draft: true, link: true},
	{name: "bản gửi tự cập nhật", versions: 1, draft: true, sent: true, follows: true},
	{name: "bản gửi đứng yên", versions: 1, draft: true, sent: true},
	{name: "đã lưu trữ", versions: 2, draft: true, archived: true},
	{name: "chỉ mình tôi", versions: 1, draft: true, onlyYou: true},
	{name: "hai bản nháp", versions: 1, draft: true, aside: true},
	{name: "đã xoá hết chữ", versions: 1, draft: true, cleared: true},
}

// note is one such canvas.
type note struct {
	noteKind
	who       *person
	id        string // the canvas; empty for one never published
	title     string
	versions  []string // the texts of its versions
	files     []obj
	unsent    draft   // what nobody has seen; its id is empty without one
	unsentIn  []obj   // its pictures
	secret    string  // the words that are only in unsent
	other     draft   // the second draft
	to        *person // who got a copy
	copy, url string  // its copy or link
}

// A secret names its owner, so that it is found in what anybody else reads.
const secretBegins = "chưa-ai-đọc-"

func secretOf(who *person, n int) string {
	return fmt.Sprintf("%s%s-số-%d", secretBegins, who.handle, n)
}

var secrets = regexp.MustCompile(secretBegins + `([a-z-]+)-số-\d+`)

// leaks are the readers who got words that only their writer had, by who asked what.
func leaks(seen map[string][]byte, people []*person) []string {
	key := map[string]string{}
	for _, p := range people {
		key[p.handle] = p.key
	}
	var out []string
	for asked, body := range seen {
		for _, m := range secrets.FindAllSubmatch(body, -1) {
			if !strings.HasPrefix(asked, key[string(m[1])]+" /") {
				out = append(out, asked+": "+string(m[0]))
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (r *run) fillNotes(ctx context.Context) {
	for i, who := range r.people {
		to := r.people[(i+1)%len(r.people)]
		if i > 0 {
			to = r.people[1+i%(len(r.people)-1)] // as sendCopies: some always accept from who
		}
		made := make([]*note, len(noteKinds))
		each(len(noteKinds), func(k int) {
			made[k] = &note{noteKind: noteKinds[k], who: who, to: to, title: fmt.Sprintf("Ghi chú %s: %s", who.handle, noteKinds[k].name)}
			r.fillNote(ctx, made[k], i*len(noteKinds)+k)
		})
		for _, n := range made {
			if n.sent && n.id != "" {
				r.do(ctx, who.token, "POST", "/artifacts/"+n.id+"/send", obj{"to": "@" + to.handle, "sync": n.follows})
				r.decideCopy(ctx, who, to, "once")
			}
		}
		r.notes = append(r.notes, made...)
	}
	r.report.say("%d canvases in %d states for the notes of v0.3.7", len(r.notes), len(noteKinds))
}

func (r *run) fillNote(ctx context.Context, n *note, i int) {
	n.files = []obj{r.file(ctx, n.who.token, "hình.png", "image/png", picture(i))}
	for v := range n.noteKind.versions {
		body := fmt.Sprintf("# %s\n\n%s\n![hình](hình.png)\n\nBản %d.\n", n.title, text(i), v+1)
		d := r.saveOld(ctx, n, body, n.title, n.files)
		out := r.do(ctx, n.who.token, "POST", "/drafts/"+d.str("id")+"/publish?revision="+show(d["revision"]), nil)
		n.id = out.str("artifact_id")
		n.versions = append(n.versions, body)
	}
	if n.edit && !older(r.options.release, "v0.3.5") {
		a := n.who.agents[0]
		r.do(ctx, n.who.token, "POST", "/grants", obj{"artifact_id": n.id, "scope": "session", "subject_id": a.id, "can_edit": true})
		filling.Lock()
		r.editing[a.id+" "+n.id] = true
		filling.Unlock()
	}
	if n.link {
		cp := r.do(ctx, n.who.token, "POST", "/artifacts/"+n.id+"/copies", obj{"host_id": r.shareHost(ctx, n.who), "sync": n.follows})
		n.copy, n.url = cp.str("id"), cp.str("link")
	}
	if n.draft {
		r.leaveUnsent(ctx, n, i)
	}
	if n.behind && r.editing[n.who.agents[0].id+" "+n.id] {
		body := n.versions[0] + "\nTrợ lý thêm dòng này.\n"
		r.do(ctx, n.who.agents[0].key, "POST", "/posts", agentVersion(n, body, 1, "behind"))
		n.versions = append(n.versions, body)
	}
	if n.archived {
		r.do(ctx, n.who.token, "POST", "/threads/"+n.id+"/status", obj{"status": "archived"})
		r.staysArchived(ctx, n)
	}
	if n.onlyYou {
		r.do(ctx, n.who.token, "POST", "/artifacts/"+n.id+"/access", obj{"rule": "owner", "hidden": true})
	}
	r.wroteText(n.who, n.versions...)
}

// staysArchived writes down that the old release publishes nothing in an archived canvas.
func (r *run) staysArchived(ctx context.Context, n *note) {
	status, out := r.try(ctx, n.who.token, "POST", "/drafts/"+n.unsent.id+"/publish", nil)
	if status != http.StatusConflict {
		r.report.problem("the old release answers %d when an archived canvas is published, so the old app's part must change: %s", status, out.failure())
	}
}

// leaveUnsent leaves changes in the canvas that were never published.
func (r *run) leaveUnsent(ctx context.Context, n *note, i int) {
	n.secret = secretOf(n.who, i)
	n.unsent = draft{who: n.who, title: n.title, artifact: n.id}
	n.unsentIn = slices.Clone(n.files)
	if !n.cleared {
		name := n.secret + ".png"
		n.unsentIn = append(n.unsentIn, r.file(ctx, n.who.token, name, "image/png", picture(1000+i)))
		n.unsent.title += " " + n.secret
		n.unsent.body = fmt.Sprintf("# %s\n\n%s\n![hình](hình.png)\n\nCâu này %s.\n\n![](%s)\n", n.title, text(i), n.secret, name)
	}
	d := r.saveOld(ctx, n, n.unsent.body, n.unsent.title, n.unsentIn)
	n.unsent.id = d.str("id")
	if n.aside {
		// Another phone, with an app that names no revision: the server puts the text that was there beside it.
		n.other = n.unsent
		n.unsent.body += "\nVà câu này từ điện thoại kia.\n"
		n.other.artifact = ""
		n.other.id = r.do(ctx, n.who.token, "POST", "/drafts", obj{"id": n.unsent.id, "artifact_id": n.id, "title": n.unsent.title,
			"body": n.unsent.body, "files": n.unsentIn}).str("other_draft")
		r.wroteText(n.who, n.other.body)
	}
	r.wroteText(n.who, n.unsent.body)
}

// saveOld is a first save as the apps of the release send it.
func (r *run) saveOld(ctx context.Context, n *note, body, title string, files []obj) obj {
	in := obj{"title": title, "body": body, "files": files, "revision": 0}
	if n.id != "" {
		in["artifact_id"], in["base_version"] = n.id, len(n.versions)
	}
	return r.do(ctx, n.who.token, "POST", "/drafts", in)
}

// agentVersion is an agent's next version of a canvas, made from version base.
func agentVersion(n *note, body string, base int, retry string) obj {
	return obj{"title": n.title, "thread_id": n.id, "base_version": base, "retry_id": retry + " " + n.id,
		"attachments": []obj{{"template": "note", "data": obj{"body": body}}}}
}

func (r *run) wroteText(who *person, texts ...string) {
	filling.Lock()
	defer filling.Unlock()
	r.written[who] = append(r.written[who], texts...)
}

// wroteOver takes a text out that its own writer has gone on with: what it became is written down.
func (r *run) wroteOver(who *person, old string) {
	filling.Lock()
	defer filling.Unlock()
	if i := slices.Index(r.written[who], old); i >= 0 {
		r.written[who] = slices.Delete(r.written[who], i, i+1)
	}
}

// lookAtNotes reads every note as its owner's agents, somebody else's agent and a stranger do.
func (a *answers) lookAtNotes(ctx context.Context, r *run) {
	each(len(r.notes), func(i int) {
		n := r.notes[i]
		if n.url != "" {
			status, body := r.get(ctx, n.url)
			a.keep("anyone", fmt.Sprintf("page of note %d", i), 200, fmt.Appendf(nil, `{"status":%d,"shows":%q}`, status, onPage(n, string(body))))
		}
		if n.id == "" {
			return
		}
		stranger := r.people[(slices.Index(r.people, n.who)+1)%len(r.people)].agents[0]
		for _, s := range append(slices.Clone(n.who.agents), stranger) {
			status, body, err := r.call(ctx, s.key, "GET", "/artifacts/"+n.id, nil)
			if !r.report.failed(err, "GET a note") {
				a.keep("an agent of "+s.owner.key, s.id+" /artifacts/"+n.id, status, body)
			}
		}
	})
}

// onPage is what a public page has of a note: its versions, and words nobody should read there.
func onPage(n *note, page string) string {
	var out []string
	for v := range n.versions {
		if strings.Contains(page, fmt.Sprintf("Bản %d.", v+1)) {
			out = append(out, fmt.Sprintf("bản %d", v+1))
		}
	}
	return strings.Join(append(out, secrets.FindAllString(page, -1)...), ", ")
}
