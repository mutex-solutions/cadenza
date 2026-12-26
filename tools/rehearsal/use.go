package main

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

// patience is how long something the server does by itself may take.
const patience = 90 * time.Second

// until asks again until ok, or gives up.
func until(ctx context.Context, ok func() bool) bool { return untilEvery(ctx, 20*poll, ok) }

func untilEvery(ctx context.Context, pause time.Duration, ok func() bool) bool {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	for !ok() {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(pause):
		}
	}
	return true
}

// use goes on with everything the old server left half done.
func (r *run) use(ctx context.Context) {
	r.signIns(ctx)
	r.waitingAnswers(ctx)
	r.restoreDeleted(ctx) // first: nobody can answer a question in a deleted artifact
	r.lateAnswers(ctx)
	r.publishDrafts(ctx)
	r.useNotes(ctx)
	r.followLinks(ctx)
	r.closeLinks(ctx)
	r.nobodyTold(ctx)
	r.decideShares(ctx)
	r.staysBlocked(ctx)
	r.finishSends(ctx)
	r.claimInvites(ctx, r.invited)
	r.pushes(ctx)
	r.useTeam(ctx)
	r.shareOriginal(ctx)
	r.report.section("The CLI of the old release on the new server (%s)", r.site.engine())
	r.useCLI(ctx, r.oldCLI, "old")
	r.report.section("The CLI of this commit on the same computer (%s)", r.site.engine())
	r.useCLI(ctx, r.newCLI, "new")
}

// signIns uses the passkeys and the phone app's sign-ins made before the upgrade.
func (r *run) signIns(ctx context.Context) {
	keys, phones := 0, 0
	app := *r.client
	app.app = true
	for _, p := range r.people {
		if p.passkey != nil && !r.report.failed(r.signInWithPasskey(ctx, p), "sign in as "+p.key+" with a passkey from before") {
			keys++
		}
		if p.refresh == "" {
			continue
		}
		out := app.do(ctx, "", "POST", "/auth/app/token", obj{"grant": "refresh_token", "refresh_token": p.refresh})
		if token := out.str("access_token"); token != "" && r.do(ctx, token, "GET", "/me", nil).str("email") == p.email {
			p.backup, p.token = p.token, token
			phones++
		}
	}
	r.report.check(keys > 0, "%d passkeys from before sign in", keys)
	r.report.check(phones > 0, "%d phone apps signed in before stay signed in and renew their key", phones)
}

// waitingAnswers has each agent pick up what waited for it.
func (r *run) waitingAnswers(ctx context.Context) {
	owed := map[*agent][]string{}
	for id, a := range r.waiting {
		owed[a] = append(owed[a], id)
	}
	total := 0
	for a, ids := range owed {
		got := r.pickUp(ctx, a)
		for _, id := range ids {
			if !slices.Contains(got, id) {
				r.report.problem("an answer that waited never reached its agent (%s of %s)", a.name, a.owner.key)
				continue
			}
			total++
		}
		if again := r.pickUp(ctx, a); len(again) > 0 {
			r.report.problem("%d answers came a second time after an agent had read them", len(again))
		}
	}
	r.report.check(total > 0, "%d answers sent before the upgrade reached %d agents, each once", total, len(owed))
}

// lateAnswers answers questions asked on the old server.
func (r *run) lateAnswers(ctx context.Context) {
	arrived := 0
	for _, q := range r.open {
		r.answer(ctx, q)
		got := r.do(ctx, q.agent.key, "GET", "/questions/"+q.id+"/wait", nil)
		if got.str("status") != "answered" || got.sub("answer").str("choice") != q.choice {
			r.report.problem("a question from before was answered, and its agent got %q", got.str("status"))
			continue
		}
		arrived++
	}
	r.report.check(arrived == len(r.open), "%d of %d questions asked before were answered after, and the agents got it", arrived, len(r.open))
}

// publishDrafts publishes text written on the old server.
func (r *run) publishDrafts(ctx context.Context) {
	kept := 0
	for _, d := range r.drafts {
		got := r.do(ctx, d.who.token, "GET", "/drafts/"+d.id, nil)
		if got.str("body") != d.body {
			r.report.problem("a draft from before has another text: %q", clip(got.str("body"), 80))
			continue
		}
		id := r.do(ctx, d.who.token, "POST", fmt.Sprintf("/drafts/%s/publish?revision=%d", d.id, got.num("revision")), nil).str("artifact_id")
		posts := r.do(ctx, d.who.token, "GET", "/threads/"+id, nil).list("posts")
		if len(posts) == 0 || posts[len(posts)-1].str("summary") != d.body || (d.artifact != "" && id != d.artifact) {
			r.report.problem("a draft from before was published with another text or in another place")
			continue
		}
		kept++
	}
	r.report.check(kept == len(r.drafts), "%d of %d drafts from before are published with their text", kept, len(r.drafts))
}

func (r *run) restoreDeleted(ctx context.Context) {
	back := 0
	for _, d := range r.deleted {
		r.do(ctx, d.who.token, "POST", "/artifacts/"+d.id+"/restore", nil)
		if r.do(ctx, d.who.token, "GET", "/threads/"+d.id, nil).sub("thread").str("title") == d.text {
			back++
		}
	}
	r.report.check(back == len(r.deleted), "%d of %d artifacts deleted before come back with Undo", back, len(r.deleted))
}

// followLinks publishes new versions of work whose public links follow it.
// They wait until a canvas was left alone for ten minutes; then the server
// brings them up to date every 30 seconds, all together.
func (r *run) followLinks(ctx context.Context) {
	waiting := map[string]string{} // link → what it must show
	var written []string
	open, kept := 0, 0
	for i, l := range r.links {
		if !l.live || i%5 != 0 {
			continue
		}
		if l.follows == "" {
			open++
			if _, body := r.get(ctx, l.url); strings.Contains(string(body), l.text) {
				kept++
			}
			continue
		}
		waiting[l.url] = fmt.Sprintf("Bản mới sau nâng cấp %d", i)
		r.write(ctx, l.owner, l.follows, l.text, joined(l.text, waiting[l.url]))
		written = append(written, l.follows)
	}
	following := len(waiting)
	r.letTimePass(ctx, quietFor, written)
	untilEvery(ctx, betweenPages, func() bool {
		maps.DeleteFunc(waiting, func(address, news string) bool {
			_, body := r.get(ctx, address)
			return strings.Contains(string(body), news)
		})
		return len(waiting) == 0
	})
	r.report.check(following > 0 && len(waiting) == 0, "%d of %d public links that follow show the version published after the upgrade", following-len(waiting), following)
	r.report.check(kept == open, "%d of %d other public links still open with their text", kept, open)
}

// closeLinks takes a public link back, as somebody does who shared too much,
// an admin takes down another one after a report, and a third is switched off.
func (r *run) closeLinks(ctx context.Context) {
	for i, who := range r.people[1:3] {
		at := slices.IndexFunc(r.links, func(l publicLink) bool { return l.live && l.owner == who })
		if at < 0 {
			continue
		}
		l := r.links[at]
		r.closed = append(r.closed, l)
		if i == 0 {
			r.do(ctx, who.token, "DELETE", "/copies/"+l.id, nil)
			continue
		}
		rep := r.do(ctx, "", "POST", "/reports", obj{"url": l.url, "reason": "other", "name": "Ann", "email": "ann@rehearsal.test", "details": "Lộ thông tin"})
		r.do(ctx, r.people[0].token, "POST", "/reports/"+rep.str("id")+"/decide", obj{"action": "disable", "note": "lộ"})
	}
	open := r.stillOpen()
	if at := slices.IndexFunc(open, func(l publicLink) bool { return l.id != "" }); at >= 0 {
		r.closed = append(r.closed, open[at])
		r.do(ctx, open[at].owner.token, "POST", "/copies/"+open[at].id, obj{"on": false})
	}
	r.report.check(len(r.closed) == 3 && r.answering(ctx, r.closed[:1], http.StatusNotFound) == 1 &&
		r.answering(ctx, r.closed[1:2], http.StatusUnavailableForLegalReasons) == 1 && r.answering(ctx, r.closed[2:], http.StatusForbidden) == 1,
		"of three public links from before, one removed, one taken down and one switched off now, each says so")
}

// decideShares answers what waited for a yes: copies from people and an agent's wish to publish.
func (r *run) decideShares(ctx context.Context) {
	accepted := 0
	for _, p := range r.people {
		for _, it := range r.do(ctx, p.token, "GET", "/shared", nil).list("items") {
			if it.str("state") != "request" {
				continue
			}
			r.do(ctx, p.token, "POST", "/shared/"+it.str("id")+"/decide", obj{"decision": "once"})
			if r.do(ctx, p.token, "GET", "/shared/"+it.str("id"), nil).sub("content").str("title") != "" {
				accepted++
			}
		}
	}
	r.report.check(accepted > 0, "%d copies sent before the upgrade were accepted and read after it", accepted)
	r.allowPublishing(ctx)
	r.askAsBefore(ctx)
}

// pushes asks a question of everybody who had a phone registered.
func (r *run) pushes(ctx context.Context) {
	reached := 0
	for i, p := range r.phones {
		// The mock owner has quiet hours: by night nothing would come.
		r.do(ctx, p.who.token, "POST", "/notifications/settings/change", obj{"quiet": obj{"on": false}})
		before := r.relay.pushes()[p.token]
		r.do(ctx, p.who.agents[0].key, "POST", "/questions", obj{"text": "Sau nâng cấp: nghe thấy không?", "why": "Thử thông báo", "if_yes": "xong", "if_no": "sửa",
			"new_thread": true, "title": "Thử thông báo", "retry_id": fmt.Sprintf("push-%d", i)})
		if until(ctx, func() bool { return r.relay.pushes()[p.token] > before }) {
			reached++
		}
	}
	r.report.check(reached == len(r.phones), "%d of %d phones registered before get a notification", reached, len(r.phones))
}

// useCLI is an agent's day with one release's CLI, paired on the old server.
func (r *run) useCLI(ctx context.Context, bin, which string) {
	c, s, owner := r.cli, cliSession, r.people[0]
	for _, args := range [][]string{{"status"}, {"list"}, {"artifacts"}, {"hosts"}, {"templates"}, {"templates", "plan"}, {"inbox"}} {
		r.must(ctx, c, bin, s, args...)
	}
	post := r.must(ctx, c, bin, s, "post", "--title", "Sau nâng cấp, CLI "+which, "--new", "--template", "progress", "--data", `{"summary":"vòng một"}`)
	r.must(ctx, c, bin, s, "post", "--title", "Sau nâng cấp, CLI "+which, "--artifact", post.str("thread"), "--template", "progress", "--data", `{"summary":"vòng hai"}`)
	asked := r.must(ctx, c, bin, s, "ask", "Xong chưa?", "--about", post.str("post"), "--choice", "Rồi", "--choice", "Chưa")
	r.answer(ctx, question{who: owner, id: asked.str("question"), choice: "Rồi"})
	waited := r.must(ctx, c, bin, s, "wait", asked.str("question"), "--timeout", "20s")
	r.report.check(waited.sub("answer").str("choice") == "Rồi", "the %s CLI asks, waits and prints the answer", which)

	reply := r.do(ctx, owner.token, "POST", "/replies", obj{"post_id": post.str("post"), "kind": "note", "text": "Thêm một dòng"}).str("reply")
	r.report.check(strings.Contains(show(r.must(ctx, c, bin, s, "inbox")), "Thêm một dòng"), "the %s CLI's inbox has the owner's note", which)
	r.must(ctx, c, bin, s, "reply", reply, "đã thêm")
	r.must(ctx, c, bin, s, "open", post.str("thread"))
	r.must(ctx, c, bin, s, "done", post.str("thread"), "--summary", "xong")
	fresh, err := r.login(ctx, bin, "laptop-"+which, owner)
	if !r.report.failed(err, "pair a new computer with the "+which+" CLI") {
		r.must(ctx, fresh, bin, "fresh-"+which, "post", "--title", "Máy mới "+which, "--new", "--template", "progress", "--data", `{"summary":"chào"}`)
		r.report.say("ok: a new computer pairs with the %s CLI and posts", which)
	}
}
