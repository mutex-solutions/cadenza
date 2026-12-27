package cli

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The server's own answer when there is nothing to say is a success.
func TestReplyAndDoneTakeTheServersEmptyAnswer(t *testing.T) {
	f := newFakeAPI(t)
	nothing := func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}\n")) }
	f.handle("POST /api/v1/replies/r_1/agent-reply", nothing)
	f.handle("POST /api/v1/threads/t_1/done", nothing)
	for _, args := range [][]string{{"reply", "r_1", "Fixed."}, {"done", "t_1"}} {
		if r := f.run("", args...); r.code != spec.ExitOK {
			t.Errorf("%v: exit %d, err %q", args, r.code, r.errOut.String())
		}
	}
}

// reply and done read nothing from the server's answer, but it must still be
// Cadenza's: a proxy's sign-in page or empty 200 means that nothing was sent.
func TestReplyAndDoneFailOnAnswersThatAreNotCadenzas(t *testing.T) {
	for name, body := range map[string]string{"empty": "", "web page": "<html>Sign in</html>"} {
		for _, args := range [][]string{{"reply", "r_1", "Fixed."}, {"done", "t_1"}} {
			f := newFakeAPI(t)
			page := func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }
			f.handle("POST /api/v1/replies/r_1/agent-reply", page)
			f.handle("POST /api/v1/threads/t_1/done", page)
			r := f.run("", args...)
			if r.code == spec.ExitOK || !strings.Contains(r.errOut.String(), "is a Cadenza server") {
				t.Errorf("%s, %s: exit %d, out %q, err %q; want an error that names the server", args[0], name, r.code, r.out.String(), r.errOut.String())
			}
		}
	}
}

func TestReplyMentionPointsToInvite(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/replies/r_1/agent-reply", map[string]bool{})
	r := f.run("", "reply", "r_1", "Check @mai `@bao`")
	if r.code != 0 || !strings.Contains(r.out.String(), "Invite") || !strings.Contains(r.out.String(), "mai") || strings.Contains(r.out.String(), "bao") {
		t.Fatalf("missing invitation guidance: %s", r.out.String())
	}
}
