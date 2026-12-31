package main

import (
	"context"
	"net/http"
)

// agentShares leaves agents' wishes to publish in every state: a link made at
// once where the owner lets agents publish, one that waits for a yes, and one
// that got a no.
func (r *run) agentShares(ctx context.Context) {
	free := r.people[1]
	name, here := r.namedHost(ctx, free)
	if !older(r.options.release, "v0.3.25") {
		// Agents ask first on this server until its owner lets them publish.
		r.do(ctx, free.token, "POST", "/share-hosts/"+here, obj{"agents_may_publish": true})
	}
	id := r.agentWork(ctx, free.agents[0], "Trợ lý tự đăng")
	out := r.shareAs(ctx, free.agents[0], id, name)
	r.links = append(r.links, publicLink{text: "Trợ lý tự đăng", url: out.str("link"), live: true, owner: free})

	who := r.people[2]
	a := who.agents[0]
	name, host := r.namedHost(ctx, who)
	r.do(ctx, who.token, "POST", "/share-hosts/"+host, obj{"agents_may_publish": false})
	id = r.agentWork(ctx, a, "Xin đăng công khai")
	r.share = agentShare{who: who, agent: a, id: id, request: r.shareAs(ctx, a, id, name).str("request_id")}
	r.share.refused = r.agentWork(ctx, a, "Không được đăng")
	no := r.shareAs(ctx, a, r.share.refused, name).str("request_id")
	r.do(ctx, who.token, "POST", "/publish-requests/"+no+"/decide", obj{"decision": "deny"})
}

// namedHost is the name and id of the person's place for public links.
func (r *run) namedHost(ctx context.Context, who *person) (name, id string) {
	id = r.shareHost(ctx, who)
	for _, h := range r.do(ctx, who.token, "GET", "/share-hosts", nil).list("hosts") {
		if h.str("id") == id {
			name = h.str("name")
		}
	}
	return name, id
}

func (r *run) agentWork(ctx context.Context, a *agent, name string) string {
	return r.do(ctx, a.key, "POST", "/posts", obj{"title": name, "summary": "Cho khách xem", "new_thread": true, "retry_id": "publish " + name,
		"attachments": []obj{{"template": "progress", "data": obj{"summary": name}}}}).str("thread")
}

func (r *run) shareAs(ctx context.Context, a *agent, artifact, host string) obj {
	return r.do(ctx, a.key, "POST", "/artifacts/"+artifact+"/share", obj{"to": host, "reason": "Khách cần xem"})
}

// allowPublishing answers a request that waited, first as the old apps do,
// which name no version, then as the new ones do.
func (r *run) allowPublishing(ctx context.Context) {
	s := r.share
	path := "/publish-requests/" + s.request + "/decide"
	switch status, out := r.try(ctx, s.who.token, "POST", path, obj{"decision": "allow"}); status {
	case http.StatusOK:
		r.report.say("ok: an app of the old release allows an agent's request from before the upgrade")
	case http.StatusConflict:
		r.report.say("to know: an app of the old release can't allow an agent's request from before the upgrade, and says: %s", out.failure())
		for _, it := range r.do(ctx, s.who.token, "GET", "/publish-requests", nil).list("requests") {
			if it.str("id") == s.request {
				r.do(ctx, s.who.token, "POST", path, obj{"decision": "allow", "version": it["version"]})
			}
		}
	default:
		r.report.problem("an app of the old release that allows an agent's request got %d: %s", status, out.failure())
	}
	got := r.do(ctx, s.agent.key, "GET", "/publish-requests/"+s.request+"/wait", nil)
	status, _ := r.get(ctx, got.str("link"))
	r.report.check(status == http.StatusOK, "an agent's request to publish from before was allowed after, and its link opens (%s, %d)", got.str("status"), status)
}

// askAsBefore checks what the owner forbade on the old server: agents still
// ask where publishing was off, and once it is on, an earlier no still holds
// and nobody else's work can be published.
func (r *run) askAsBefore(ctx context.Context) {
	s := r.share
	name, host := r.namedHost(ctx, s.who)
	out := r.shareAs(ctx, s.agent, r.agentWork(ctx, s.agent, "Xin đăng sau nâng cấp"), name)
	r.report.check(out.str("status") == "waiting" && out.str("link") == "", "an agent still has to ask where its owner turned publishing off (%s)", out.str("status"))

	r.do(ctx, s.who.token, "POST", "/share-hosts/"+host, obj{"agents_may_publish": true})
	wish := obj{"to": name, "reason": "Khách cần xem"}
	status, _ := r.try(ctx, s.agent.key, "POST", "/artifacts/"+s.refused+"/share", wish)
	r.report.check(status == http.StatusForbidden, "an agent can't publish what its owner said no to before, also with publishing on (%d)", status)
	status, _ = r.try(ctx, s.agent.key, "POST", "/artifacts/"+r.people[1].made[0]+"/share", wish)
	r.report.check(status == http.StatusNotFound, "an agent can't publish somebody else's work (%d)", status)
}
