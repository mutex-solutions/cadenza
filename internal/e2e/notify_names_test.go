package e2e

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/relaytest"
)

// What the push relay reads when nobody chose anything: agents Cadenza knows,
// @names and the computer. Not a word an agent or a person wrote, not as their
// name either; "No names" sends no text at all.
func TestTheRelayReadsNoFreeName(t *testing.T) {
	relay := relaytest.New([]byte(strings.Repeat("k", 32)), time.Now)
	rs := httptest.NewServer(relay)
	t.Cleanup(rs.Close)
	w := &town{t: t, mail: openMailbox(t)}
	w.base = startWith(t, "", map[string]string{
		"CADENZA_SMTP_URL": "smtp://" + w.mail.addr, "CADENZA_SMTP_FROM": "Cadenza <cadenza@e2e.test>",
		"CADENZA_SIGNUP": "open", "CADENZA_SHARE_HOSTS_LOOPBACK": "1", "CADENZA_PUSH_RELAY": rs.URL,
		ownAddr: "127.0.0.1:0", "CADENZA_DISCOVERY": "off", "CADENZA_UPDATE_CHECK": "off",
	})
	w.base.must(w.base.owner, "POST", "/api/v1/server/mode", obj{"mode": "public"})
	long := w.settle(w.base.owner, "long", "Long Nguyen")
	khoa := w.join("khoa", "Freely chosen")

	server := str(long.ok("GET", "/api/v1/push/config", nil), "relay_server")
	handle := (&system{t: t, url: rs.URL}).must("", "POST", "/v1/handles", obj{"platform": "fcm", "token": "longs-phone", "server": server})
	long.ok("POST", "/api/v1/devices", obj{"provider": "relay", "token": handle, "name": "phone"})
	if shows := str(long.ok("GET", "/api/v1/notifications/settings", nil), "shows"); shows != "who" {
		t.Fatalf("nobody chose, and notifications show %q", shows)
	}
	// The news of the owner's own sign-in may come after the phone is there.
	delivered := func() (all []relaytest.Delivery) {
		for _, d := range relay.Delivered() {
			if d.Kind != "device" {
				all = append(all, d)
			}
		}
		return all
	}
	seen := 0
	next := func() (title, text string) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); len(delivered()) <= seen; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("the relay got only %+v; the log: %v", relay.Delivered(), long.ok("GET", "/api/v1/notifications", nil))
			}
		}
		d := delivered()[seen]
		seen++
		if read := strings.ToLower(d.Title + " " + d.Text); strings.Contains(read, "free") || strings.Contains(read, "plan") {
			t.Errorf("the relay read %q, %q", d.Title, d.Text)
		}
		return d.Title, d.Text
	}
	says := func(title, text string) {
		t.Helper()
		if gotTitle, gotText := next(); gotTitle != title || gotText != text {
			t.Errorf("the relay read %q, %q; want %q, %q", gotTitle, gotText, title, text)
		}
	}
	machine := str(list(long.ok("GET", "/api/v1/machines", nil), "machines")[0], "name")

	own := long.posts("Free plan", "Dates.")
	says("Claude Code posted work to look at", "On “"+machine+"”.")
	long.env = map[string]string{"CADENZA_SESSION": "s-9", "CADENZA_AGENT": "freely named"}
	long.posts("Second free plan", "Dates.")
	says("An agent posted work to look at", "On “"+machine+"”.")

	long.ok("POST", "/api/v1/artifacts/"+own.thread+"/people", obj{"to": "@khoa", "role": "view"})
	khoa.ok("POST", "/api/v1/shared/"+own.thread+"/decide", obj{"decision": "once"})
	says("@khoa can now open something you shared", "Open Cadenza to see it.")

	khoa.env = map[string]string{"CADENZA_SESSION": "s-9", "CADENZA_AGENT": "freely named"}
	theirs := khoa.posts("Their free plan", "Dates.")
	khoa.ok("POST", "/api/v1/artifacts/"+theirs.thread+"/people", obj{"to": "@long", "role": "edit"})
	long.ok("POST", "/api/v1/shared/"+theirs.thread+"/decide", obj{"decision": "once"})
	says("@khoa shared something with you", "Open Cadenza to see it.")
	khoa.asks(theirs, "Is the free date right?")
	says("An agent asks a question", "In something @khoa shared.")

	long.ok("POST", "/api/v1/notifications/settings/change", obj{"shows": "nothing"})
	khoa.asks(theirs, "A second free question?")
	says("", "")
}
