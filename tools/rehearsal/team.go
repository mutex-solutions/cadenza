package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// team is another server, which holds pages and copies for the first one. It
// stays on the old release while the first is upgraded, and follows later.
type team struct {
	*client
	host  host
	site  site
	srv   *server
	lan   *person // has an account there
	owner *person
	id    string // the share host on the first server
	pages []teamPage
}

// teamPage is an artifact of the first server's owner with a public page on
// the team's server.
type teamPage struct{ artifact, copy, url, text string }

const teamText = "Trang trên máy chủ của nhóm"

// openTeam starts the team's server on the old release, with an account for
// lan, and connects the first server's owner to it.
func (r *run) openTeam(ctx context.Context) error {
	port, _, err := freePorts()
	if err != nil {
		return err
	}
	t := &team{host: r.host}
	t.host.port, t.host.locked = port, false
	t.client = newClient(t.host.url(), r.report, r.options.release)
	if t.site, err = newSite(ctx, r.dir, "rehearsal_team", r.pg); err != nil {
		return err
	}
	r.team = t
	if t.srv, _, err = t.host.start(ctx, r.oldServer, t.site); err != nil {
		return err
	}
	t.owner = &person{key: "the team's owner", handle: "nhom.minh"} // "team" is kept for the server itself since v0.3.8
	t.owner.token = t.do(ctx, "", "POST", "/auth/setup", obj{"password": ownerPassword, "accept_terms": "rehearsal-1"}).str("token")
	t.do(ctx, t.owner.token, "POST", "/server/mode", obj{"mode": "public"})
	t.do(ctx, t.owner.token, "POST", "/people", obj{"name": "Nhóm", "handle": t.owner.handle})
	t.lan = &person{key: "lan", handle: "lan", email: "lan@rehearsal.test"}
	app := *t.client
	app.app = true
	sent := app.do(ctx, "", "POST", "/auth/email", obj{"email": t.lan.email, "accept_terms": "rehearsal-1", "app_key": appKey("lan")})
	code, err := r.mail.code(ctx, t.lan.email)
	if err != nil {
		return err
	}
	out := app.do(ctx, "", "POST", "/auth/app/token", obj{"grant": "email_code", "attempt": sent.str("attempt"), "code": code,
		"app_key": appKey("lan"), "device_name": "Pixel 9"})
	t.lan.token, t.lan.refresh = out.str("access_token"), out.str("refresh_token")
	t.do(ctx, t.lan.token, "POST", "/people", obj{"name": "Lan", "handle": "lan"})

	key := t.do(ctx, t.owner.token, "POST", "/host-keys", obj{"label": "nhà"}).str("key")
	owner := r.people[0]
	t.id = r.do(ctx, owner.token, "POST", "/share-hosts", obj{"name": "Nhóm", "url": t.base, "key": key}).str("id")
	r.do(ctx, owner.token, "POST", "/share-hosts/"+t.id, obj{"publishes": true})
	for i := range 4 {
		text := fmt.Sprintf("%s %d", teamText, i)
		id := r.write(ctx, owner, "", text, joined(text, "Ai có liên kết đều đọc được."))
		cp := r.do(ctx, owner.token, "POST", "/artifacts/"+id+"/copies", obj{"host_id": t.id})
		t.pages = append(t.pages, teamPage{artifact: id, copy: cp.str("id"), url: cp.str("link"), text: text})
	}
	id := r.write(ctx, owner, "", "Gửi cho Lan", "Chỉ Lan đọc.")
	r.do(ctx, owner.token, "POST", "/artifacts/"+id+"/send", obj{"host_id": t.id, "to": "@lan"})
	return nil
}

func (r *run) closeTeam(ctx context.Context) {
	if r.team == nil {
		return
	}
	if r.team.srv != nil {
		r.team.srv.kill()
	}
	r.drop(ctx, r.team.site)
}

func (r *run) opens(ctx context.Context, p teamPage) bool {
	_, body := r.team.get(ctx, p.url)
	return strings.Contains(string(body), p.text)
}

// useTeam goes on with what the team's server holds: first while it is still
// on the old release, then after it is upgraded too.
func (r *run) useTeam(ctx context.Context) {
	t, owner := r.team, r.people[0]
	r.report.section("Pages on another server (%s)", r.site.engine())
	open := 0
	for _, p := range t.pages {
		if r.opens(ctx, p) {
			open++
		}
	}
	r.report.check(open == len(t.pages), "%d of %d pages from before open on a server that is still on the old release", open, len(t.pages))
	end := time.Now().Add(24 * time.Hour).UnixMilli()
	r.tryTeamPages(ctx, end)
	r.do(ctx, owner.token, "DELETE", "/copies/"+t.pages[1].copy, nil)
	r.report.check(!r.opens(ctx, t.pages[1]), "Unpublish works on a server of the old release")

	if r.report.failed(t.srv.stop(), "stop the team's server") {
		return
	}
	var err error
	if t.srv, _, err = t.host.start(ctx, r.newServer, t.site); r.report.failed(err, "upgrade the team's server") {
		return
	}
	r.useUpgradedTeam(ctx, end)
	for _, a := range alarms(t.srv.log) {
		r.report.problem("in the log of the team's server: %s", a)
	}
}

// tryTeamPages uses the other server while only the first has been upgraded.
func (r *run) tryTeamPages(ctx context.Context, end int64) {
	t, owner := r.team, r.people[0]
	can := r.do(ctx, owner.token, "GET", "/share-hosts/"+t.id+"/can", nil)
	// A v0.3.9 host already has page controls. Leave page zero untouched
	// for the rollback comparison, and change a different page after upgrade.
	if !older(r.options.release, "v0.3.9") {
		r.report.check(can["set_pages"] == true && can["tell"] == true && can["match_email"] == true, "the other server still supports pages and matching email (%v)", can)
		r.setTeamPage(ctx, &t.pages[3], end)
		r.do(ctx, owner.token, "POST", "/copies/"+t.pages[3].copy+"/tell", obj{"to": "@lan"})
		r.makeTeamPage(ctx, teamText+" mới 1", end)
		return
	}
	r.report.check(can["set_pages"] != true && can["tell"] != true && can["match_email"] != true, "the app learns that this server can't end, switch off or tell (%v)", can)

	fresh := r.write(ctx, owner, "", "Chưa đăng", "Có hạn.")
	r.refusedThere(ctx, "a new page with an end", "/artifacts/"+fresh+"/copies", obj{"host_id": t.id, "ends_at": end})
	r.report.check(len(r.do(ctx, owner.token, "GET", "/artifacts/"+fresh+"/copies", nil).list("copies")) == 0, "nothing was made for the page that was refused")
	r.refusedThere(ctx, "the switch", "/copies/"+t.pages[0].copy, obj{"on": false})
	r.refusedThere(ctx, "a new address", "/copies/"+t.pages[0].copy+"/renew", obj{"link": t.pages[0].url})
	r.refusedThere(ctx, "telling somebody", "/copies/"+t.pages[0].copy+"/tell", obj{"to": "@lan"})
	r.report.check(r.opens(ctx, t.pages[0]), "the page is as it was after each refusal")
}

func (r *run) refusedThere(ctx context.Context, what, path string, in obj) {
	status, out := r.try(ctx, r.people[0].token, "POST", path, in)
	r.report.check(status == http.StatusConflict && out.sub("error").str("reason") == "old_host", "%s is refused, because the other server is older (%d %s)", what, status, out.sub("error").str("reason"))
}

// useUpgradedTeam sets the pages that an older server held until now.
func (r *run) useUpgradedTeam(ctx context.Context, end int64) {
	t, owner := r.team, r.people[0]
	r.report.check(r.opens(ctx, t.pages[0]) && !r.opens(ctx, t.pages[1]), "the other server's own upgrade opens and closes nothing")
	r.setTeamPage(ctx, &t.pages[2], end)

	app := *t.client
	app.app = true // its token lasts 15 minutes, and the rehearsal may take longer
	t.lan.token = app.do(ctx, "", "POST", "/auth/app/token", obj{"grant": "refresh_token", "refresh_token": t.lan.refresh}).str("access_token")
	before := len(t.do(ctx, t.lan.token, "GET", "/shared", nil).list("items"))
	r.report.check(before == 1, "lan still has what was sent from the first server (%d rows)", before)
	withPages := before
	if !older(r.options.release, "v0.3.9") {
		withPages++
		got := len(t.do(ctx, t.lan.token, "GET", "/shared?pages=true", nil).list("items"))
		r.report.check(got == withPages && r.opens(ctx, t.pages[3]), "lan still has the page at its new address after the other server's upgrade")
	}
	r.do(ctx, owner.token, "POST", "/copies/"+t.pages[2].copy+"/tell", obj{"to": "@lan"})
	for _, asks := range []struct {
		path string
		want int
	}{{"/shared", before}, {"/shared?pages=true", withPages + 1}} {
		got := len(t.do(ctx, t.lan.token, "GET", asks.path, nil).list("items"))
		r.report.check(got == asks.want, "after lan was told about the page, %s has %d rows, and %d before", asks.path, got, before)
	}
	r.makeTeamPage(ctx, teamText+" mới", end)
}

func (r *run) setTeamPage(ctx context.Context, page *teamPage, end int64) {
	t, owner := r.team, r.people[0]
	at := "/copies/" + page.copy
	r.do(ctx, owner.token, "POST", at, obj{"on": false, "ends_at": end})
	status, body := t.get(ctx, page.url)
	r.report.check(status == http.StatusForbidden && !strings.Contains(string(body), page.text), "a page from before is switched off (%d)", status)
	r.do(ctx, owner.token, "POST", at, obj{"on": true})
	old := page.url
	page.url = r.do(ctx, owner.token, "POST", at+"/renew", obj{"link": old}).str("link")
	status, _ = t.get(ctx, old)
	r.report.check(status == http.StatusNotFound && page.url != old && r.opens(ctx, *page), "it is on again, at a new address only (%d at the old one)", status)
}

func (r *run) makeTeamPage(ctx context.Context, text string, end int64) {
	t, owner := r.team, r.people[0]
	id := r.write(ctx, owner, "", text, joined(text, "Đăng sau nâng cấp."))
	cp := r.do(ctx, owner.token, "POST", "/artifacts/"+id+"/copies", obj{"host_id": t.id, "ends_at": end})
	t.pages = append(t.pages, teamPage{artifact: id, copy: cp.str("id"), url: cp.str("link"), text: text})
	r.report.check(r.opens(ctx, t.pages[len(t.pages)-1]), "a page with an end opens on the other server")
}

// listForTeam asks, before going back, what the other server keeps that the
// backup doesn't know, and what the backup knows that is gone there.
func (r *run) listForTeam(ctx context.Context, used site) {
	out, err := r.host.tool(ctx, r.newServer, used, "host-copies", r.upgraded.UTC().Format(time.RFC3339))
	if r.report.failed(err, "list what other servers keep") {
		return
	}
	changes := map[string]string{} // link → change
	for _, c := range out.list("copies") {
		changes[c.str("link")] = c.str("change")
	}
	p := r.team.pages
	r.report.check(changes[p[1].url] == "removed" && changes[p[2].url] == "changed" && changes[p[len(p)-1].url] == "made" && changes[p[0].url] == "",
		"host-copies names the page that was removed, changed and made on the other server since the upgrade, of %d lines, and not the one nobody touched", len(changes))
}

// tool runs one of the server program's commands on a site and reads the JSON it prints.
func (h host) tool(ctx context.Context, bin string, s site, args ...string) (obj, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env, cmd.Dir = h.env(s), s.dir
	b, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", strings.Join(args, " "), err)
	}
	var out obj
	return out, json.Unmarshal(b, &out)
}

// invite is an email that went to an address without an account.
type invite struct{ address, token string }

// inviteStranger sends work to an address nobody has here.
func (r *run) inviteStranger(ctx context.Context, address string) invite {
	owner := r.people[0]
	id := r.write(ctx, owner, "", "Mời "+address, "Dành cho bạn.")
	r.do(ctx, owner.token, "POST", "/artifacts/"+id+"/send", obj{"to": address})
	mail, err := r.mail.find(ctx, address, inviteLink)
	r.report.failed(err, "read the invite to "+address)
	return invite{address: address, token: strings.TrimPrefix(mail, "/invites/")}
}

// claimInvites tries both invites with another account. Only links sent
// before v0.3.9 were good for an address other than the one invited.
func (r *run) claimInvites(ctx context.Context, before invite) {
	other := r.people[len(r.people)-1]
	count := func() int { return len(r.do(ctx, other.token, "GET", "/shared", nil).list("items")) }
	had := count()
	want := r.claimBefore(ctx, before, other, had)
	r.report.check(count() == want, "claiming the earlier invite leaves %d items", want)
	if !older(r.options.release, "v0.3.9") {
		token, err := r.signInByEmail(ctx, before.address)
		if !r.report.failed(err, "sign in as the invited person") {
			out := r.do(ctx, token, "POST", "/invites/claim", obj{"token": before.token})
			r.report.check(len(out.list("items")) == 1, "the invited person gets the copy after the upgrade")
		}
	}
	after := r.inviteStranger(ctx, "sau@rehearsal.test")
	status, out := r.try(ctx, other.token, "POST", "/invites/claim", obj{"token": after.token})
	r.report.check(status == http.StatusForbidden && out.sub("error").str("reason") == "other_address" && count() == want,
		"an invite made after the upgrade is refused for an account with another address (%d %s)", status, out.sub("error").str("reason"))
}

func (r *run) claimBefore(ctx context.Context, before invite, other *person, had int) int {
	if older(r.options.release, "v0.3.9") {
		r.do(ctx, other.token, "POST", "/invites/claim", obj{"token": before.token})
		return had + 1
	}
	status, out := r.try(ctx, other.token, "POST", "/invites/claim", obj{"token": before.token})
	r.report.check(status == http.StatusForbidden && out.sub("error").str("reason") == "other_address", "the earlier invite still requires its address (%d %s)", status, out.sub("error").str("reason"))
	return had
}

// nobodyTold checks that the upgrade alone gives nobody a page.
func (r *run) nobodyTold(ctx context.Context) {
	told := slices.ContainsFunc(r.people, func(p *person) bool {
		return slices.ContainsFunc(r.do(ctx, p.token, "GET", "/shared?pages=true", nil).list("items"), func(it obj) bool { return it.str("what") != "copy" })
	})
	r.report.check(!told, "nobody has a page under Shared with you that nobody told them about")
}
