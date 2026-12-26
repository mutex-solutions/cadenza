package main

import (
	"context"
	"fmt"
	"slices"
)

const (
	liveText = "Trang công khai còn mở"
	backText = "Trang vừa gỡ"
	goneText = "Trang gỡ từ lâu"
	shared   = 12 // of each kind, per person
)

// shareAll makes public links and sends copies to people, in every state they can be in.
func (r *run) shareAll(ctx context.Context) {
	for n, who := range r.people {
		host := r.shareHost(ctx, who)
		each(shared, func(i int) {
			r.publish(ctx, who, host, publicLink{text: fmt.Sprintf("%s %s %d", liveText, who.handle, i), live: true, follows: map[bool]string{true: "yes"}[i%2 == 0]})
		})
		each(shared/3, func(i int) {
			r.publish(ctx, who, host, publicLink{text: fmt.Sprintf("%s %s %d", backText, who.handle, i)})
			r.publish(ctx, who, host, publicLink{text: fmt.Sprintf("%s %s %d", goneText, who.handle, i)})
		})
		if n > 0 {
			r.sendCopies(ctx, who, r.people[1+n%(len(r.people)-1)])
		}
	}
	r.takeDown(ctx)
	r.agentShares(ctx)
	r.blockSender(ctx)
	r.loseAnswers(ctx)
}

// shareHost is this server as the place for the person's public links.
func (r *run) shareHost(ctx context.Context, who *person) string {
	for _, h := range r.do(ctx, who.token, "GET", "/share-hosts", nil).list("hosts") {
		if h["disconnected"] != true {
			return h.str("id")
		}
	}
	return r.do(ctx, who.token, "POST", "/share-hosts/here", obj{}).str("id")
}

// write publishes a canvas with this text.
func (r *run) write(ctx context.Context, who *person, artifact, name, body string) string {
	d := r.do(ctx, who.token, "POST", "/drafts", obj{"artifact_id": artifact, "title": name, "body": body})
	return r.do(ctx, who.token, "POST", "/drafts/"+d.str("id")+"/publish", nil).str("artifact_id")
}

func (r *run) publish(ctx context.Context, who *person, host string, l publicLink) {
	id := r.write(ctx, who, "", l.text, joined(l.text, "Ai có liên kết đều đọc được."))
	cp := r.do(ctx, who.token, "POST", "/artifacts/"+id+"/copies", obj{"host_id": host, "sync": l.follows != ""})
	l.id, l.url, l.owner = cp.str("id"), cp.str("link"), who
	if l.follows != "" {
		l.follows = id
	}
	if !l.live {
		r.do(ctx, who.token, "DELETE", "/copies/"+cp.str("id"), nil)
	}
	filling.Lock()
	defer filling.Unlock()
	r.links = append(r.links, l)
}

// sendCopies sends work to another person, who opens, always accepts,
// declines or leaves it.
func (r *run) sendCopies(ctx context.Context, from, to *person) {
	if from == to {
		return
	}
	for i, answer := range []string{"once", "decline", "", "always", ""} {
		name := fmt.Sprintf("Gửi %s từ %s %d", to.handle, from.handle, i)
		id := r.write(ctx, from, "", name, text(i))
		r.do(ctx, from.token, "POST", "/artifacts/"+id+"/send", obj{"to": "@" + to.handle, "sync": i == 3})
		if answer == "" {
			continue
		}
		r.decideCopy(ctx, from, to, answer)
	}
}

// decideCopy answers the newest copy that waits, and reads it unless it was declined.
func (r *run) decideCopy(ctx context.Context, from, to *person, answer string) {
	for _, it := range r.do(ctx, to.token, "GET", "/shared", nil).list("items") {
		if it.str("state") != "request" || it.sub("from").str("handle") != from.handle {
			continue
		}
		r.do(ctx, to.token, "POST", "/shared/"+it.str("id")+"/decide", obj{"decision": answer})
		if answer != "decline" {
			r.do(ctx, to.token, "GET", "/shared/"+it.str("id"), nil)
		}
		return
	}
}

// takeDown reports a page of the admin and one of somebody else, and takes that one down: nobody decides about their own.
func (r *run) takeDown(ctx context.Context) {
	admin := r.people[0]
	theirs := slices.IndexFunc(r.links, func(l publicLink) bool { return l.live && l.owner != admin })
	for _, i := range []int{0, theirs} {
		l := &r.links[i]
		out := r.do(ctx, "", "POST", "/reports", obj{"url": l.url, "reason": "other", "name": "Ann", "email": "ann@rehearsal.test", "details": "Đây là thư rác"})
		if i == theirs {
			r.do(ctx, admin.token, "POST", "/reports/"+out.str("id")+"/decide", obj{"action": "disable", "note": "rác"})
			l.live = false
		}
	}
}
