package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// lateBody runs then before its first byte is read: the call is let in, and
// its body still on the way.
type lateBody struct {
	io.Reader
	then func()
}

func (b *lateBody) Read(p []byte) (int, error) {
	if b.then != nil {
		b.then()
		b.then = nil
	}
	return b.Reader.Read(p)
}

// An answer whose device is signed out while it is on its way is refused like
// one that comes later, and the computer gets nothing of it.
func TestAnAnswerOnItsWayWhenItsDeviceIsSignedOut(t *testing.T) {
	f := newKeyFlow(t)
	f.state("key-helper-pair", f.pairing(), spec.KeyState{State: "new"})
	f.approve()
	id, asked := f.request("TOKEN", newRecipient(t))
	f.state("key-ask", asked, spec.KeyState{State: "waiting"})
	_, other := f.h.Owner(t) // the same person's second browser
	o, err := f.h.Access.Authenticate(t.Context(), other)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := keywire.Seal([]byte(asked.Request), [][]byte{[]byte(markerKey)}, keywire.QuarterHour, 0)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(spec.Answer{Sealed: keywire.Base64(sealed), Duration: int64(keywire.QuarterHour)})
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, then := range []func(){func() {
		if err := f.h.Signin.EndOtherDevices(t.Context(), o); err != nil {
			t.Error(err)
		}
	}, nil} {
		e, _ := spec.LookupKey("key-answer")
		r := httptest.NewRequest(e.Method, strings.NewReplacer("{id}", id).Replace(e.Path), &lateBody{strings.NewReader(string(body)), then})
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+f.owner)
		w := httptest.NewRecorder()
		f.h.API.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("the answer: %d %s", w.Code, w.Body)
		}
		said = append(said, w.Body.String())
	}
	if said[0] != said[1] {
		t.Errorf("on its way it heard %s, later %s", said[0], said[1])
	}
	var got keywire.State
	f.ok("key-check", f.say(id, keywire.Statement{Op: keywire.OpCheck}), &got, id)
	if got.State != keywire.Waiting || got.Sealed != "" {
		t.Errorf("the computer hears %s with %d sealed letters", got.State, len(got.Sealed))
	}
}
