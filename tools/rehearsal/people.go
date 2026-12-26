package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/softauthn"
)

// person is somebody with an account.
type person struct {
	key     string // how the report names them
	handle  string
	email   string
	token   string // the web session from before the upgrade
	refresh string // the phone app's
	backup  string // the token the backup knows, once the phone app has a newer one
	passkey *softauthn.Authenticator
	agents  []*agent
	made    []string // artifacts of the bulk, for reading and probing
}

// agent is one agent session on a paired computer.
type agent struct {
	owner   *person
	machine string // key
	id      string
	key     string // the session's key
	name    string // "" for one that did not say what it is
}

var newPeople = []struct{ handle, name string }{
	{"anh-nguyen", "Nguyễn Thị Ánh"}, {"duc-tran", "Trần Đức"}, {"huong", "Lê Hương Giang"}, {"quynh", "Phạm Quỳnh Như"}, {"omar", "عمر الحداد"},
}

// signUpAll makes the accounts beside the mock world's, in the phone app, and
// gives some a passkey.
func (r *run) signUpAll(ctx context.Context) {
	app := *r.client
	app.app = true
	for i, p := range newPeople {
		who := &person{key: p.handle, handle: p.handle, email: p.handle + "@rehearsal.test"}
		sent := app.do(ctx, "", "POST", "/auth/email", obj{"email": who.email, "accept_terms": "rehearsal-1", "app_key": appKey(p.handle)})
		code, err := r.mail.code(ctx, who.email)
		if r.report.failed(err, "sign up "+p.handle) {
			continue
		}
		out := app.do(ctx, "", "POST", "/auth/app/token", obj{"grant": "email_code", "attempt": sent.str("attempt"), "code": code,
			"app_key": appKey(p.handle), "device_name": "Pixel 9"})
		who.token, who.refresh = out.str("access_token"), out.str("refresh_token")
		r.do(ctx, who.token, "POST", "/people", obj{"name": p.name, "handle": p.handle})
		r.people = append(r.people, who)
		if i%2 == 0 {
			r.addPasskey(ctx, who)
		}
	}
}

func appKey(handle string) string { return strings.Repeat(handle+"-key-", 6) }

func (r *run) addPasskey(ctx context.Context, who *person) {
	who.passkey = softauthn.New()
	start := r.do(ctx, who.token, "POST", "/auth/passkeys/start", obj{"name": "Điện thoại của " + who.handle})
	options, _ := json.Marshal(start["options"])
	made, err := who.passkey.Create(options, r.host.url())
	if r.report.failed(err, "make a passkey") {
		return
	}
	r.do(ctx, who.token, "POST", "/auth/passkeys/finish", obj{"ceremony_id": start.str("ceremony_id"), "response": json.RawMessage(made)})
}

// signInWithPasskey signs in with the passkey made on the old server.
func (r *run) signInWithPasskey(ctx context.Context, who *person) error {
	status, start := r.try(ctx, "", "POST", "/auth/passkey/start", obj{})
	if status != 200 {
		return fmt.Errorf("start answered %d: %s", status, start.failure())
	}
	options, err := json.Marshal(start["options"])
	if err != nil {
		return err
	}
	answer, err := who.passkey.Get(options, r.host.url())
	if err != nil {
		return err
	}
	status, out := r.try(ctx, "", "POST", "/auth/passkey/finish", obj{"ceremony_id": start.str("ceremony_id"), "response": json.RawMessage(answer)})
	if status != 200 || out.str("token") == "" {
		return fmt.Errorf("finish answered %d: %s", status, out.failure())
	}
	if me := r.do(ctx, out.str("token"), "GET", "/me", nil); me.str("email") != who.email {
		return fmt.Errorf("signed in as %q", me.str("email"))
	}
	return nil
}

// pair adds a computer to an account, as cadenza login and the app do together.
func (r *run) pair(ctx context.Context, who *person, name string) string {
	r.paired++
	from := r.from(r.paired)
	start := from.do(ctx, "", "POST", "/pair", obj{"hostname": name})
	r.do(ctx, who.token, "POST", "/pair/approve", obj{"code": start.str("code"), "name": name})
	return from.do(ctx, "", "POST", "/pair/"+start.str("pair_id")+"/poll", obj{"secret": start.str("secret")}).str("machine_key")
}

// session starts an agent session on a computer. Without a name it says
// neither which agent it is nor where it works.
func (r *run) session(ctx context.Context, who *person, machine string, n int, name string) *agent {
	in := obj{"agent": "other", "agent_session_id": fmt.Sprintf("rehearsal-%s-%d", who.handle, n)}
	if name != "" {
		in = obj{"agent": name, "agent_session_id": in["agent_session_id"], "cwd": fmt.Sprintf("/home/%s/dự-án-%d", who.handle, n), "repo": "acme/cửa-hàng"}
	}
	out := r.do(ctx, machine, "POST", "/sessions", in)
	a := &agent{owner: who, machine: machine, id: out.str("session_id"), key: out.str("session_key"), name: name}
	who.agents = append(who.agents, a)
	return a
}

// phone registers a phone's push token through the relay stand-in, as the app does.
func (r *run) phone(ctx context.Context, who *person, token string) {
	server := r.do(ctx, who.token, "GET", "/push/config", nil).str("relay_server")
	handle, err := r.relay.handle(ctx, token, server)
	if r.report.failed(err, "register a phone at the relay") {
		return
	}
	r.do(ctx, who.token, "POST", "/devices", obj{"provider": "relay", "name": "Pixel 9 của " + who.handle, "token": obj{"handle": handle}})
	r.phones = append(r.phones, phone{who: who, token: token})
}

// signInByEmail signs in or creates an account in a browser.
func (r *run) signInByEmail(ctx context.Context, email string) (string, error) {
	// The code works only in the browser that asked, so this one keeps cookies.
	jar, err := cookiejar.New(nil)
	if err != nil {
		return "", err
	}
	b := &client{base: r.base, report: r.report, http: &http.Client{Timeout: time.Minute, Jar: jar, Transport: r.http.Transport}}
	sent := b.do(ctx, "", "POST", "/auth/email", obj{"email": email, "accept_terms": "rehearsal-1"})
	code, err := r.mail.code(ctx, email)
	if err != nil {
		return "", err
	}
	return b.do(ctx, "", "POST", "/auth/email/code", obj{"attempt": sent.str("attempt"), "code": code}).str("token"), nil
}
