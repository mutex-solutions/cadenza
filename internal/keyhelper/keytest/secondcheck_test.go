package keytest_test

import (
	"bufio"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net"
	"os"
	"regexp"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Two callers of one socket are two connections, also when whoever serves the
// socket hands the same context to both.
func TestServeTellsConnectionsApart(t *testing.T) {
	talk := keytest.TalkNamed("a key, from asking to the end")
	talk.Steps = talk.Steps[:4] // the program asks, another caller tries to use it
	v, _ := example(keytest.Story{})
	helper := talk.Helper(v)
	conns := map[string]net.Conn{}
	err := talk.Replay(keytest.Values{}, func(on string, m keywire.Control) (r keywire.Reply) {
		if conns[on] == nil {
			mine, theirs := net.Pipe()
			defer t.Cleanup(func() { mine.Close() })
			conns[on] = mine
			go func() { _ = keytest.Serve(t.Context(), theirs, helper) }()
		}
		line, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conns[on].Write(append(line, '\n')); err != nil {
			t.Fatal(err)
		}
		if line, err = bufio.NewReader(conns[on]).ReadBytes('\n'); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(line, &r); err != nil {
			t.Fatal(err)
		}
		return r
	})
	if err != nil || helper.Done() != nil {
		t.Errorf("%v, %v", err, helper.Done())
	}
}

// Every name in the examples has a value. Those of statements stand in their story.
func TestEveryNameInTheExamplesHasAValue(t *testing.T) {
	raw, err := os.ReadFile("testdata/transcripts.json")
	if err != nil {
		t.Fatal(err)
	}
	v, _ := example(keytest.Story{})
	for _, s := range keytest.Stories() {
		for name := range s.Statements {
			v[name], v[name+"_sig"] = "x", "x"
		}
	}
	names := regexp.MustCompile(`\$\w+`).FindAllString(string(raw), -1)
	if len(names) < 50 {
		t.Fatalf("%d names", len(names))
	}
	for _, name := range names {
		if v[name[1:]] == nil {
			t.Errorf("%s has no value", name)
		}
	}
}

// All asks, also the ones that say nothing, have a key of their own.
func TestNoTwoAsksShareAKey(t *testing.T) {
	v, _ := example(keytest.Story{})
	seen := map[string]string{}
	for _, name := range []string{"request", "request_2", "request_short"} {
		r, err := keywire.ParseRequest([]byte(v[name].(string)))
		if err != nil {
			t.Fatal(err)
		}
		if other := seen[string(r.Key)]; other != "" {
			t.Errorf("%s has the key of %s", name, other)
		}
		seen[string(r.Key)] = name
	}
	if v["sealed"] == v["sealed_2"] {
		t.Error("two seals have the same bytes")
	}
}

// Null is no way to say ordinary approval, and unblock belongs to no other call.
func TestOnlyFalseOnApproveIsLeftOut(t *testing.T) {
	story := keytest.StoryNamed("a key, from pairing to the end")
	for _, c := range []struct {
		route string
		value any
	}{{"key-helper-approve", nil}, {"key-answer", false}} {
		v, id := example(story)
		call := over(t, story.Server(v, id.Public()))
		if err := story.Replay(v, func(k keytest.Call) (int, []byte) {
			if k.Route == c.route {
				k.Send["unblock"] = c.value
			}
			return call(k)
		}); err == nil {
			t.Errorf("unblock %v on %s is taken", c.value, c.route)
		}
	}
}

// The certificate a program gets is good for as long as its request.
func TestExamplesAgreeOnTheirTimes(t *testing.T) {
	v, _ := example(keytest.Story{})
	r, err := keywire.ParseRequest([]byte(v["request"].(string)))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode([]byte(v["issuer"].(string)))
	if block == nil {
		t.Fatal("no certificate")
	}
	issuer, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if r.Asked != noon.Unix() || r.Deadline != v["deadline"] || issuer.NotBefore.Unix() != r.Asked-60 || issuer.NotAfter.Unix() != r.Deadline {
		t.Errorf("asked %d, until %d, the program is told %v, certificate from %s to %s", r.Asked, r.Deadline, v["deadline"], issuer.NotBefore, issuer.NotAfter)
	}
}

// Every call that carries a signed message has an example of a newer and of a broken one.
func TestEverySignedCallHasANewerAndABrokenExample(t *testing.T) {
	got := map[string]bool{}
	for _, s := range keytest.Stories() {
		for _, c := range s.Steps {
			if c.Status >= 400 {
				got[c.Route+" "+c.Kind+" "+c.Reason] = true
			}
		}
	}
	for _, route := range []string{"key-helper-pair", "key-ask", "key-check", "key-end"} {
		if !got[route+" conflict "+kernel.ReasonNeedsUpdate] || !got[route+" invalid "] {
			t.Errorf("%s has not both", route)
		}
	}
}
