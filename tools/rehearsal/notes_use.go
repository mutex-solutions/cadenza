package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Going on with the canvases of notes.go after the upgrade: a third of the
// people do nothing, a third write in an app of today, whose canvases save
// themselves, and a third stay with the old app. Whoever does what, every
// text that was ever on the server must still be there at the end.

const (
	// swept is how long the server needs to have looked at every draft once by itself.
	swept = 80 * time.Second
	// restsFor and quietFor are longer than a canvas must rest before the server keeps its text, and before its copies take it.
	restsFor = 6 * time.Minute
	quietFor = 11 * time.Minute
	// betweenPages is how often a public page is asked for: the server allows one address 300 a minute.
	betweenPages = 4 * time.Second
)

func (r *run) useNotes(ctx context.Context) {
	groups := map[int][]*note{}
	for _, n := range r.notes {
		g := slices.Index(r.people, n.who) % 3
		groups[g] = append(groups[g], n)
	}
	r.goOnToday(ctx, groups[1])
	r.goOnWithTheOldApp(ctx, groups[2])
	r.leftAlone(ctx, groups[0])
	r.nothingLost(ctx)
}

// each note's part, counted and reported together.
func (r *run) withNotes(notes []*note, what string, do func(*note) error) {
	good := make([]bool, len(notes))
	each(len(notes), func(i int) {
		err := do(notes[i])
		good[i] = !r.report.failed(err, fmt.Sprintf("%s, canvas %q", what, notes[i].name))
	})
	ok := len(slices.DeleteFunc(good, func(g bool) bool { return !g }))
	r.report.check(len(notes) > 0 && ok == len(notes), "%d of %d canvases: %s", ok, len(notes), what)
}

// today is a canvas open in an app whose canvases save themselves.
type today struct {
	r        *run
	n        *note
	draft    string
	revision any
	artifact string
	base     int
	title    string
	files    []obj
}

func (t *today) save(ctx context.Context, body string) (int, obj) {
	in := obj{"title": t.title, "body": body, "files": t.files, "revision": t.revision, "live": true}
	if t.draft != "" {
		in["id"] = t.draft
	}
	if t.artifact != "" {
		in["artifact_id"], in["base_version"] = t.artifact, t.base
	}
	status, out := t.r.try(ctx, t.n.who.token, "POST", "/drafts", in)
	if status == http.StatusOK {
		t.draft, t.revision = out.str("id"), out["revision"]
	}
	return status, out
}

// write is a save that must be taken.
func (t *today) write(ctx context.Context, body string) error {
	if status, out := t.save(ctx, body); status != http.StatusOK {
		return fmt.Errorf("a save answered %d: %s", status, out.failure())
	}
	t.r.wroteText(t.n.who, body)
	return nil
}

func (t *today) keep(ctx context.Context) error {
	status, out := t.r.try(ctx, t.n.who.token, "POST", fmt.Sprintf("/drafts/%s/publish?revision=%s&keep=true", t.draft, show(t.revision)), nil)
	if status != http.StatusCreated {
		return fmt.Errorf("keeping answered %d: %s", status, out.failure())
	}
	t.artifact, t.base = out.str("artifact_id"), out.num("version")
	return nil
}

// refused checks that a save or post got a conflict that names the canvas.
func refused(what string, status int, out obj, artifact string) error {
	if status != http.StatusConflict || out.sub("error").str("artifact_id") != artifact {
		return fmt.Errorf("%s answered %d, want a conflict that names the canvas: %s", what, status, out.failure())
	}
	return nil
}

func (r *run) texts(ctx context.Context, who *person, artifact string) []string {
	var out []string
	for _, p := range r.do(ctx, who.token, "GET", "/threads/"+artifact, nil).list("posts") {
		out = append(out, p.str("summary"))
	}
	return out
}

func (r *run) wantTexts(ctx context.Context, n *note, artifact string, want []string) error {
	if got := r.texts(ctx, n.who, artifact); !slices.Equal(got, want) {
		return fmt.Errorf("it has %d versions, want %d; the last is %q", len(got), len(want), clip(strings.Join(got[max(0, len(got)-1):], ""), 80))
	}
	return nil
}

// goOnToday writes on in every canvas with an app of today.
func (r *run) goOnToday(ctx context.Context, notes []*note) {
	r.withNotes(notes, "an app of today goes on with the text from before and keeps it as the next version", func(n *note) error { return r.goOn(ctx, n) })
	copies := slices.DeleteFunc(slices.Clone(notes), func(n *note) bool { return !n.link && !n.sent })
	r.withNotes(copies, "its copy or link does not show words just written", func(n *note) error { return r.copyWaits(ctx, n) })
	follow := slices.DeleteFunc(slices.Clone(copies), func(n *note) bool { return !n.follows })
	r.withNotes(follow[:1], "Update now sends them at once", func(n *note) error {
		r.do(ctx, n.who.token, "POST", "/copies/"+n.copy+"/update", nil)
		if !r.copyShows(ctx, n) {
			return errors.New("the copy still has the old text")
		}
		return nil
	})
	r.letTimePass(ctx, quietFor, artifacts(follow))
	r.withNotes(follow, "a copy that keeps up to date has them after ten quiet minutes", func(n *note) error {
		if !untilEvery(ctx, betweenPages, func() bool { return r.copyShows(ctx, n) }) {
			return errors.New("the copy never took them")
		}
		return nil
	})
	still := slices.DeleteFunc(slices.Clone(copies), func(n *note) bool { return n.follows })
	r.withNotes(still, "any other copy never has them", func(n *note) error {
		if r.copyShows(ctx, n) {
			return errors.New("the copy took them, though it doesn't keep up to date")
		}
		return nil
	})
	edited := slices.DeleteFunc(slices.Clone(notes), func(n *note) bool { return !r.agentMayEdit(n) })
	if older(r.options.release, "v0.3.5") {
		r.report.say("not tried: an agent that edits a canvas from before; %s had none", r.options.release)
	} else {
		r.withNotes(edited, "its agent and its writer change it in turn, and neither covers the other", func(n *note) error { return r.inTurn(ctx, n) })
	}
	r.keptByItself(ctx, notes[len(notes)-1])
}

func artifacts(notes []*note) []string {
	out := make([]string, len(notes))
	for i, n := range notes {
		out[i] = n.id
	}
	return out
}

func (r *run) agentMayEdit(n *note) bool { return n.id != "" && r.editing[n.who.agents[0].id+" "+n.id] }

// openNote is the canvas as an app of today finds it.
func (r *run) openNote(ctx context.Context, n *note) (*today, string, error) {
	t := &today{r: r, n: n, revision: 0, artifact: n.id, base: len(n.versions), title: n.title, files: n.files}
	if n.id != "" {
		if err := r.wantTexts(ctx, n, n.id, n.versions); err != nil {
			return nil, "", err
		}
		seen := r.do(ctx, n.who.token, "GET", "/threads/"+n.id, nil).sub("draft")
		if seen.str("id") != n.unsent.id || seen["live"] == true || seen["dirty"] == true {
			return nil, "", fmt.Errorf("the canvas names its draft as %s", show(seen))
		}
	}
	if n.unsent.id == "" {
		return t, n.versions[len(n.versions)-1], nil
	}
	d := r.do(ctx, n.who.token, "GET", "/drafts/"+n.unsent.id, nil)
	if d.str("body") != n.unsent.body || d.str("title") != n.unsent.title || len(d.list("files")) != len(n.unsentIn) || d["live"] == true {
		return nil, "", fmt.Errorf("the draft is another one: %s", clip(show(d), 200))
	}
	t.draft, t.revision, t.title, t.files = n.unsent.id, d["revision"], n.unsent.title, n.unsentIn
	return t, n.unsent.body, nil
}

func (r *run) goOn(ctx context.Context, n *note) error {
	t, body, err := r.openNote(ctx, n)
	if err != nil {
		return err
	}
	if !n.cleared {
		body += "\nViết tiếp bằng app mới.\n"
	}
	if n.behind && len(n.versions) > 1 {
		t.base = 1
		status, out := t.save(ctx, body)
		if err := refused("a save made from an earlier version", status, out, n.id); err != nil {
			return err
		}
		t.base = len(n.versions)
	}
	if err := t.write(ctx, body); err != nil {
		return err
	}
	if n.unsent.id != "" {
		r.wroteOver(n.who, n.unsent.body)
	}
	if err := t.keep(ctx); err != nil {
		return err
	}
	n.versions = append(n.versions, body)
	if err := r.wantTexts(ctx, n, t.artifact, n.versions); err != nil {
		return err
	}
	if slices.Contains(fields([]byte(show(r.do(ctx, n.who.token, "GET", "/drafts", nil))), "drafts"), t.draft) {
		return errors.New("the canvas is still listed as a draft")
	}
	fresh := n.id == ""
	n.id = t.artifact
	if err := r.staysAsItWas(ctx, n, fresh); err != nil || !n.aside {
		return err
	}
	return r.goOnBeside(ctx, n)
}

// staysAsItWas checks that writing on opened the canvas to nobody and took it out of no archive.
func (r *run) staysAsItWas(ctx context.Context, n *note, fresh bool) error {
	if status := r.do(ctx, n.who.token, "GET", "/threads/"+n.id, nil).sub("thread").str("status"); (status == "archived") != n.archived {
		return fmt.Errorf("the canvas is %s now", status)
	}
	if !fresh && !n.onlyYou {
		return nil
	}
	access := r.do(ctx, n.who.token, "GET", "/artifacts/"+n.id+"/access", nil)
	if access.str("rule") != "owner" || access["hidden"] != true {
		return fmt.Errorf("others than its owner may read it: %s", clip(show(access), 200))
	}
	for _, a := range n.who.agents {
		if status, _ := r.try(ctx, a.key, "GET", "/artifacts/"+n.id, nil); status != http.StatusNotFound {
			return fmt.Errorf("an agent that asks for it gets %d", status)
		}
	}
	return nil
}

// goOnBeside opens the other draft: it becomes a canvas of its own.
func (r *run) goOnBeside(ctx context.Context, n *note) error {
	beside := &note{noteKind: noteKind{name: n.name + ", bản kia"}, who: n.who, title: n.title, unsent: n.other, unsentIn: n.unsentIn}
	if err := r.goOn(ctx, beside); err != nil {
		return fmt.Errorf("the draft beside it: %w", err)
	}
	filling.Lock()
	defer filling.Unlock()
	r.notes = append(r.notes, beside)
	return nil
}

func (r *run) copyWaits(ctx context.Context, n *note) error {
	cp := r.do(ctx, n.who.token, "GET", "/artifacts/"+n.id+"/copies", nil).list("copies")
	if len(cp) != 1 {
		return fmt.Errorf("it has %d copies", len(cp))
	}
	n.copy = cp[0].str("id")
	if waits := cp[0].num("waits_until") > 0; waits != n.follows {
		return fmt.Errorf("the list of copies says that it waits: %t", waits)
	}
	if r.copyShows(ctx, n) {
		return errors.New("the copy has them already")
	}
	return nil
}

// copyShows says if the words that were unsent before the upgrade are in the canvas's copy or on its page.
func (r *run) copyShows(ctx context.Context, n *note) bool {
	if n.url != "" {
		_, body := r.get(ctx, n.url)
		return strings.Contains(string(body), n.secret)
	}
	for _, it := range r.do(ctx, n.to.token, "GET", "/shared", nil).list("items") {
		if it.str("state") == "request" || it.sub("from").str("handle") != n.who.handle {
			continue
		}
		if strings.Contains(show(r.do(ctx, n.to.token, "GET", "/shared/"+it.str("id"), nil)), n.secret) {
			return true
		}
	}
	return false
}

// letTimePass makes canvases look as if nobody had touched them for a while: no rehearsal waits ten minutes.
func (r *run) letTimePass(ctx context.Context, d time.Duration, artifacts []string) {
	in, ms := "('"+strings.Join(artifacts, "','")+"')", d.Milliseconds()
	r.report.failed(r.site.exec(ctx, fmt.Sprintf("UPDATE posts SET created_at = created_at - %d WHERE thread_id IN %s", ms, in),
		fmt.Sprintf("UPDATE drafts SET updated_at = updated_at - %d WHERE artifact_id IN %s", ms, in)), "let time pass")
}

// inTurn has the canvas's agent read and post while its writer writes.
func (r *run) inTurn(ctx context.Context, n *note) error {
	a, view := n.who.agents[0], r.do(ctx, n.who.token, "GET", "/threads/"+n.id, nil).sub("draft")
	t := &today{r: r, n: n, draft: view.str("id"), revision: view["revision"], artifact: n.id, base: len(n.versions), title: n.title, files: n.files}
	add := func(line string) string { return n.versions[len(n.versions)-1] + "\n" + line + "\n" }

	first := add("Trợ lý đọc được câu này.")
	if err := t.write(ctx, first); err != nil {
		return err
	}
	read := r.do(ctx, a.key, "GET", "/artifacts/"+n.id, nil)
	n.versions = append(n.versions, first)
	if read.num("version") != len(n.versions) || !strings.Contains(show(read), "Trợ lý đọc được câu này.") {
		return fmt.Errorf("the agent read version %d, want %d with what was just written", read.num("version"), len(n.versions))
	}
	second := add("Viết trong lúc trợ lý làm.")
	if err := t.write(ctx, second); err != nil {
		return err
	}
	status, out := r.try(ctx, a.key, "POST", "/posts", agentVersion(n, first+"\nTrợ lý không thấy.\n", len(n.versions), "blind"))
	if err := refused("an agent's version made without the words just written", status, out, n.id); err != nil {
		return err
	}
	n.versions = append(n.versions, second)
	if err := r.wantTexts(ctx, n, n.id, n.versions); err != nil {
		return err
	}
	third := add("Trợ lý viết sau khi đọc lại.")
	r.do(ctx, a.key, "POST", "/posts", agentVersion(n, third, len(n.versions), "seen"))
	n.versions = append(n.versions, third)
	r.wroteText(n.who, third)
	status, out = t.save(ctx, second+"\nChưa thấy bản của trợ lý.\n")
	if err := refused("a save made without the agent's version", status, out, n.id); err != nil {
		return err
	}
	view = r.do(ctx, n.who.token, "GET", "/threads/"+n.id, nil).sub("draft")
	t.revision = view["revision"]
	last := add("Cả hai cùng có.")
	if err := errors.Join(t.write(ctx, last), t.keep(ctx)); err != nil {
		return err
	}
	n.versions = append(n.versions, last)
	return r.wantTexts(ctx, n, n.id, n.versions)
}

// keptByItself leaves a canvas in the middle of a sentence.
func (r *run) keptByItself(ctx context.Context, n *note) {
	t := &today{r: r, n: n, revision: 0, title: "Bỏ dở " + n.who.handle}
	if r.report.failed(t.write(ctx, "Một."), "start a canvas") || r.report.failed(t.keep(ctx), "keep it") ||
		r.report.failed(t.write(ctx, "Một. Hai, rồi đi mất"), "write on") {
		return
	}
	n = &note{who: n.who, id: t.artifact}
	r.letTimePass(ctx, restsFor, []string{n.id})
	kept := untilEvery(ctx, time.Second, func() bool {
		return r.wantTexts(ctx, n, n.id, []string{"Một.", "Một. Hai, rồi đi mất"}) == nil
	})
	r.report.check(kept, "a canvas left in the middle is kept as a version by the server itself")
	filling.Lock()
	defer filling.Unlock()
	r.notes = append(r.notes, n)
}

// leftAlone checks, once the server has gone through all drafts by itself,
// that those nobody touched are as they were.
func (r *run) leftAlone(ctx context.Context, notes []*note) {
	select {
	case <-ctx.Done():
	case <-time.After(time.Until(r.upgraded.Add(swept))):
	}
	r.withNotes(notes, "nobody goes on with it, and it stays as it was", func(n *note) error {
		_, _, err := r.openNote(ctx, n)
		return err
	})
	a := &answers{seen: map[string][]byte{}}
	for i, p := range r.people {
		if i%3 != 0 {
			continue
		}
		a.person(ctx, r, p, r.people[(i+1)%len(r.people)])
	}
	r.notes, notes = notes, r.notes
	a.lookAtNotes(ctx, r)
	r.notes = notes
	found := slices.DeleteFunc(leaks(a.seen, r.people), func(l string) bool { return !r.untouched(l) })
	for _, l := range found {
		r.report.problem("words nobody but their writer had are read later by %s", l)
	}
	r.report.check(len(found) == 0, "their words are still read by nobody else")
}

// untouched says that the words in a leak are of somebody who did nothing after the upgrade.
func (r *run) untouched(leak string) bool {
	for i, p := range r.people {
		if i%3 == 0 && strings.Contains(leak, secretBegins+p.handle+"-số-") {
			return true
		}
	}
	return false
}

// nothingLost finds every text that was ever saved in a version or in a draft.
func (r *run) nothingLost(ctx context.Context) {
	total, gone := 0, 0
	for _, p := range r.people {
		have := map[string]bool{}
		draft := func(id string) { have[r.do(ctx, p.token, "GET", "/drafts/"+id, nil).str("body")] = true }
		for _, d := range r.do(ctx, p.token, "GET", "/drafts", nil).list("drafts") {
			draft(d.str("id"))
		}
		for _, n := range r.notes {
			if n.who != p || n.id == "" {
				continue
			}
			view := r.do(ctx, p.token, "GET", "/threads/"+n.id, nil)
			for _, v := range view.list("posts") {
				have[v.str("summary")] = true
			}
			if id := view.sub("draft").str("id"); id != "" {
				draft(id)
			}
		}
		for _, w := range r.written[p] {
			total++
			if !have[w] {
				gone++
				r.report.problem("a text of %s is in no version and no draft: %q", p.key, clip(w, 120))
			}
		}
	}
	r.report.check(gone == 0 && total > 0, "%d of %d texts ever saved in these canvases are in a version or a draft", total-gone, total)
}
