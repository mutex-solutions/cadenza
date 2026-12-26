package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// What sharing leaves open on a used server: people who blocked others, and
// public links whose answer was lost on the way.

// blocking is somebody who blocked a person that goes on sending to them.
type blocking struct {
	who, sender *person
	id          string // the sender, as the other knows them
	was         string // what the old server told the sender
}

// blockSender has somebody block a person who sent them a copy.
func (r *run) blockSender(ctx context.Context) {
	b := blocking{who: r.people[3], sender: r.people[6]}
	r.sendTo(ctx, b.sender, b.who, "trước khi bị chặn", "")
	for _, it := range r.do(ctx, b.who.token, "GET", "/shared", nil).list("items") {
		if it.sub("from").str("handle") == b.sender.handle {
			b.id = it.sub("from").str("id")
		}
	}
	r.do(ctx, b.who.token, "POST", "/people/"+b.id+"/block", nil)
	b.was = r.sendTo(ctx, b.sender, b.who, "sau khi bị chặn", "")
	r.blocking = b
}

// sendTo sends a new canvas and says what the sender hears.
func (r *run) sendTo(ctx context.Context, from, to *person, name, sendID string) string {
	id := r.write(ctx, from, "", "Gửi "+name, name)
	in := obj{"to": "@" + to.handle}
	if sendID != "" {
		in["send_id"] = sendID
	}
	first := r.do(ctx, from.token, "POST", "/artifacts/"+id+"/send", in)
	if sendID != "" {
		again := r.do(ctx, from.token, "POST", "/artifacts/"+id+"/send", in)
		r.report.check(first.str("id") != "" && again.str("id") == first.str("id"), "the same send asked again is the same copy")
	}
	return first.str("state")
}

func (r *run) getsFrom(ctx context.Context, b blocking) int {
	return len(slices.DeleteFunc(r.do(ctx, b.who.token, "GET", "/shared", nil).list("items"), func(it obj) bool {
		return it.sub("from").str("handle") != b.sender.handle
	}))
}

// staysBlocked sends again to somebody who blocked the sender, as an old app
// and as one of today, and then has them unblocked.
func (r *run) staysBlocked(ctx context.Context) {
	b := r.blocking
	old := r.sendTo(ctx, b.sender, b.who, "sau nâng cấp, app cũ", "")
	said := []string{b.was, old}
	if r.sendsOnce(ctx) {
		said = append(said, r.sendTo(ctx, b.sender, b.who, "sau nâng cấp, app mới", "rehearsal-blocked"))
	}
	same := len(slices.Compact(slices.Clone(said))) == 1
	r.report.check(b.id != "" && same && r.getsFrom(ctx, b) == 0, "somebody blocked before the upgrade still reaches nobody, and hears the same as before (%s)", strings.Join(said, ", "))
	r.do(ctx, b.who.token, "DELETE", "/people/"+b.id+"/block", nil)
	r.sendTo(ctx, b.sender, b.who, "sau khi bỏ chặn", "")
	r.report.check(r.getsFrom(ctx, b) > 0, "once unblocked, they reach the person again")
}

// sendsOnce says if the server takes a send_id (v0.3.8).
func (r *run) sendsOnce(ctx context.Context) bool {
	who := r.people[1]
	return len(who.made) > 0 && r.do(ctx, who.token, "GET", "/artifacts/"+who.made[0]+"/copies", nil).sub("left") != nil
}

// lostAnswer is a public link whose answer never came back: the sender's
// side has it as not confirmed, and the page may be there or not.
type lostAnswer struct {
	publicLink
	artifact, host string
	arrived        bool
	again          bool // its owner sends it again; the others remove it
}

func (l lostAnswer) String() string {
	return fmt.Sprintf("page there: %t, sent again: %t", l.arrived, l.again)
}

// loseAnswers makes the links; forgetAnswers then takes the answers away.
func (r *run) loseAnswers(ctx context.Context) {
	who := r.people[4]
	host := r.shareHost(ctx, who)
	for i, l := range []lostAnswer{{arrived: true, again: true}, {again: true}, {arrived: true}, {}} {
		l.text, l.owner, l.host = fmt.Sprintf("Liên kết chưa xác nhận %d", i), who, host
		l.artifact = r.write(ctx, who, "", l.text, joined(l.text, "Không ai biết đã gửi được chưa."))
		cp := r.do(ctx, who.token, "POST", "/artifacts/"+l.artifact+"/copies", obj{"host_id": host})
		l.id, l.url = cp.str("id"), cp.str("link")
		r.lost = append(r.lost, l)
	}
}

// forgetAnswers are the statements that leave the database as a server does
// that was killed between asking for a page and hearing of it.
func forgetAnswers(lost []lostAnswer) []string {
	var out []string
	for _, l := range lost {
		if !l.arrived {
			out = append(out, fmt.Sprintf(`DELETE FROM copies WHERE id = (SELECT remote_id FROM sent_copies WHERE id = '%s')`, l.id))
		}
		out = append(out, fmt.Sprintf(`UPDATE sent_copies SET remote_id = '', link = '' WHERE id = '%s'`, l.id))
	}
	return out
}

// finishSends sends such links again as an app of the old release does, or
// removes them.
func (r *run) finishSends(ctx context.Context) {
	good := 0
	for _, l := range r.lost {
		if err := r.finishSend(ctx, l); !r.report.failed(err, "a link that was not confirmed ("+l.String()+")") {
			good++
		}
	}
	r.report.check(good > 0 && good == len(r.lost), "%d of %d public links whose answer was lost before are finished or removed after, and none is there twice", good, len(r.lost))
}

func (r *run) finishSend(ctx context.Context, l lostAnswer) error {
	copies := func() []obj {
		return r.do(ctx, l.owner.token, "GET", "/artifacts/"+l.artifact+"/copies", nil).list("copies")
	}
	if c := copies(); len(c) != 1 || c[0].str("state") != "unconfirmed" {
		return fmt.Errorf("the list says %s", clip(show(c), 200))
	}
	if !l.again {
		r.do(ctx, l.owner.token, "DELETE", "/copies/"+l.id, nil)
		// The list is the artifact's history: a removed link stays in it.
		c := copies()
		if _, body := r.get(ctx, l.url); strings.Contains(string(body), l.text) || len(c) != 1 || c[0].str("state") != "removed" {
			return fmt.Errorf("it was removed, and the list says %s", clip(show(c), 400))
		}
		return nil
	}
	link := r.do(ctx, l.owner.token, "POST", "/artifacts/"+l.artifact+"/copies", obj{"host_id": l.host}).str("link")
	if _, body := r.get(ctx, link); !strings.Contains(string(body), l.text) {
		return fmt.Errorf("its page %q doesn't show it", link)
	}
	if c := copies(); len(c) != 1 || c[0].str("link") != link || l.arrived && link != l.url {
		return fmt.Errorf("it was at %s, is at %s, and the list says %s", l.url, link, clip(show(c), 200))
	}
	return nil
}
