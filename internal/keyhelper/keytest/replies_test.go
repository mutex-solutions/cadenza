package keytest_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func TestTalksGiveTheCallerReadableMessages(t *testing.T) {
	for _, talk := range keytest.Talks() {
		t.Run(talk.Name, func(t *testing.T) {
			v, id := example(keytest.Story{})
			h := talk.Helper(v)
			caller := keytest.Values{"server": home.Server, "account": home.Account, "machine": home.Machine}
			connections := map[string]context.Context{}
			err := talk.Replay(caller, func(on string, m keywire.Control) keywire.Reply {
				if connections[on] == nil {
					connections[on] = context.WithValue(t.Context(), t, on)
				}
				r := h.Do(connections[on], m)
				if r.OK && (m.Op == "ask" || m.Op == "pair") {
					readable(t, id, m, r)
				}
				return r
			})
			if err != nil || h.Done() != nil {
				t.Fatalf("%v, %v", err, h.Done())
			}
		})
	}
}

// readable checks that the helper of id signed the reply, and that it is about m.
func readable(t *testing.T, id *keytest.Identity, m keywire.Control, r keywire.Reply) {
	t.Helper()
	body, prefix := []byte(r.Statement), keywire.PrefixPair
	if m.Op == "ask" {
		body, prefix = []byte(r.Request), keywire.PrefixRequest
		q, err := keywire.ParseRequest(body)
		if err != nil || q.ID != r.ID || q.SaysTask != m.SaysTask || q.SaysAgent != m.SaysAgent || q.SaysWhy != m.SaysWhy {
			t.Errorf("ask reply does not describe the ask: %v", err)
		}
	} else if p, err := keywire.ParsePair(body); err != nil || p.Context != home || p.Helper != id.ID() {
		t.Errorf("pair reply does not describe the helper: %v", err)
	}
	sig, err := keywire.FromBase64(r.Sig)
	if err != nil || keywire.Verify(id.Public(), prefix, keywire.Signed{Body: body, Sig: sig}) != nil {
		t.Errorf("%s reply has no usable signature", m.Op)
	}
}

func TestWaitGivesTheAdapterACertificateAndPass(t *testing.T) {
	v, _ := example(keytest.Story{})
	talk := keytest.TalkNamed("a key, from asking to the end")
	h := talk.Helper(v)
	got := keytest.Values{}
	connections := map[string]context.Context{}
	if err := talk.Replay(got, func(on string, m keywire.Control) keywire.Reply {
		if connections[on] == nil {
			connections[on] = context.WithValue(t.Context(), t, on)
		}
		return h.Do(connections[on], m)
	}); err != nil {
		t.Fatal(err)
	}
	issuer, _ := got["issuer"].(string)
	if !x509.NewCertPool().AppendCertsFromPEM([]byte(issuer)) {
		t.Error("wait gave no issuer certificate")
	}
	pass, _ := got["pass"].(string)
	encoded, ok := strings.CutPrefix(pass, "cdzpass_")
	if raw, err := keywire.FromBase64(encoded); !ok || err != nil || len(raw) != 32 {
		t.Error("wait did not give a pass with 32 encoded bytes")
	}
}

func TestTalkDoesNotAcceptEndOnTheAskingConnectionAsAnotherCallersEnd(t *testing.T) {
	talk := keytest.TalkNamed("a key, from asking to the end")
	v, _ := example(keytest.Story{})
	h := talk.Helper(v)
	program, adapter, late := context.WithValue(t.Context(), t, 0), context.WithValue(t.Context(), t, 1), context.WithValue(t.Context(), t, 2)
	err := talk.Replay(keytest.Values{}, func(on string, m keywire.Control) keywire.Reply {
		switch on {
		case "adapter":
			return h.Do(adapter, m)
		case "late":
			return h.Do(late, m)
		default: // Run both the program and the other caller on one connection.
			return h.Do(program, m)
		}
	})
	if err == nil && h.Done() == nil {
		t.Error("the same connection got closed and then exit for end")
	}
}

func TestStoriesIncludeAnUpdateRefusal(t *testing.T) {
	for _, s := range keytest.Stories() {
		for _, c := range s.Steps {
			if c.Reason == kernel.ReasonNeedsUpdate && c.Status >= 400 {
				return
			}
		}
	}
	t.Error("no call shows how the server replies when an update is needed")
}

func TestStoryAcceptsExplicitFalseForOrdinaryApproval(t *testing.T) {
	s := keytest.StoryNamed("a key, from pairing to the end")
	v, id := example(s)
	server := s.Server(v, id.Public())
	call := over(t, server)
	err := s.Replay(v, func(c keytest.Call) (int, []byte) {
		if c.Route == "key-helper-approve" {
			c.Send["unblock"] = false
		}
		return call(c)
	})
	if err != nil || server.Done() != nil {
		t.Fatalf("%v, %v", err, server.Done())
	}
}

func TestStoriesShowAnAnswerWithoutAWarning(t *testing.T) {
	for _, s := range keytest.Stories() {
		for _, c := range s.Steps {
			_, seen := c.Send["seen_warn"]
			if c.Route == "key-answer" && !seen && c.Kind == string(kernel.KindInvalid) {
				return
			}
		}
	}
	t.Error("no invalid answer without seen_warn")
}

func TestStoriesPlayForEachCaller(t *testing.T) {
	for _, s := range keytest.Stories() {
		for _, who := range []string{keytest.WhoSession, keytest.WhoOwner, keytest.WhoHelper} {
			t.Run(s.Name+"/"+who, func(t *testing.T) {
				v, id := example(s)
				server := s.Server(v, id.Public(), who)
				part := s
				part.Steps = slices.DeleteFunc(slices.Clone(s.Steps), func(c keytest.Call) bool { return c.Who != who })
				if err := part.Replay(v, over(t, server)); err != nil || server.Done() != nil {
					t.Fatalf("%v, %v", err, server.Done())
				}
			})
		}
	}
}

func TestDifferentAsksHaveTheirOwnPublicKeys(t *testing.T) {
	v, _ := example(keytest.StoryNamed("refused"))
	read := func(name string) keywire.Request {
		s, _ := v[name].(string)
		r, err := keywire.ParseRequest([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	a, b := read("request"), read("request_2")
	if a.ID != b.ID && bytes.Equal(a.Key, b.Key) {
		t.Error("two request IDs share one answer key")
	}
}

func TestRelayKeepsTheFirstEnd(t *testing.T) {
	r := &keytest.Relay{ID: "kr_1", Reply: keyhelper.CheckReply{State: "live"}}
	for _, reason := range []string{keywire.EndExit, keywire.EndStop} {
		if err := r.End(t.Context(), r.ID, reason, 2, 200); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.Check(t.Context(), r.ID, 1, 0)
	if err != nil || got.Result != keywire.EndExit || r.Uses != 2 || r.Last != 200 {
		t.Errorf("after another end and an older check: %s, %d/%d, %v; want exit, 2/200", got.Result, r.Uses, r.Last, err)
	}
}
