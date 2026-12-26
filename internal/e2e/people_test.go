package e2e

// Several people on one server, each with an account, an app and an agent of
// their own, for the cases where one opens an artifact to the others.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// mailbox is a mail server that keeps what it is sent. Each address has a
// channel, so a test waits for its email and for nothing else.
type mailbox struct {
	addr string
	got  chan letter
	kept []letter
}

type letter struct{ to, text string }

func openMailbox(t *testing.T) *mailbox {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	m := &mailbox{addr: ln.Addr().String(), got: make(chan letter, 100)}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go m.talk(c)
		}
	}()
	return m
}

func (m *mailbox) talk(c net.Conn) {
	defer c.Close()
	in := textproto.NewReader(bufio.NewReader(c))
	say := func(line string) { _, _ = io.WriteString(c, line+"\r\n") }
	say("220 e2e")
	to := ""
	for {
		line, err := in.ReadLine()
		if err != nil {
			return
		}
		switch verb, _, _ := strings.Cut(strings.ToUpper(line), " "); verb {
		case "RCPT":
			from, end := strings.Index(line, "<"), strings.Index(line, ">")
			to = line[from+1 : end]
			say("250 ok")
		case "DATA":
			say("354 go on")
			raw, err := in.ReadDotBytes()
			if err != nil {
				return
			}
			text, _ := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(raw)))
			m.got <- letter{to: to, text: string(text)}
			say("250 kept")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

// find is what want finds in the next email to the address that has it.
// Emails of others are kept for whoever asks for them.
func (m *mailbox) find(t *testing.T, to string, want *regexp.Regexp) (found, text string) {
	t.Helper()
	late := time.After(20 * time.Second)
	for i := 0; ; i++ {
		if i == len(m.kept) {
			select {
			case l := <-m.got:
				m.kept = append(m.kept, l)
			case <-late:
				t.Fatalf("no email to %s has %s; %d emails came", to, want, len(m.kept))
			}
		}
		if l := m.kept[i]; l.to == to {
			if hit := want.FindStringSubmatch(l.text); hit != nil {
				m.kept = append(m.kept[:i:i], m.kept[i+1:]...)
				return hit[1], l.text
			}
		}
	}
}

// person is somebody on a town's server: do and must are their app, cadenza
// is their agent.
type person struct {
	*system
	handle string
}

// town is one server many people use, and its emails.
type town struct {
	t         *testing.T
	base      *system
	mail      *mailbox
	long, mai *person
}

// openTown starts a Public server with Long, who runs it, and Mai, each with
// a paired computer.
func openTown(t *testing.T, url string) *town {
	t.Helper()
	w := &town{t: t, mail: openMailbox(t)}
	w.base = startWith(t, url, map[string]string{
		"CADENZA_SMTP_URL": "smtp://" + w.mail.addr, "CADENZA_SMTP_FROM": "Cadenza <cadenza@e2e.test>",
		"CADENZA_SIGNUP": "open", "CADENZA_SHARE_HOSTS_LOOPBACK": "1",
	})
	w.base.shows = spec.ShowsAuthors
	w.base.must(w.base.owner, "POST", "/api/v1/server/mode", obj{"mode": "public"})
	w.long = w.settle(w.base.owner, "long", "Long Nguyen")
	w.mai = w.join("mai", "Long, your human")
	return w
}

// onEachTown runs a case in a new town per database.
func onEachTown(t *testing.T, rule func(t *testing.T, w *town)) {
	t.Helper()
	dbs := map[string]string{"sqlite": ""}
	if url := os.Getenv(postgresEnv); url != "" {
		dbs["postgres"] = url
	}
	for name, url := range dbs {
		t.Run(name, func(t *testing.T) { rule(t, openTown(t, url)) })
	}
}

// join is somebody signing up by email, with a computer of theirs.
func (w *town) join(handle, name string) *person {
	w.t.Helper()
	return w.settle(w.signIn(handle+"@acme.dev"), handle, name)
}

// signIn signs in with the emailed code, which makes the account the first time.
func (w *town) signIn(email string) string {
	w.t.Helper()
	post := func(path string, in any, cookies []*http.Cookie) (*http.Response, obj) {
		b, _ := json.Marshal(in)
		req, _ := http.NewRequest("POST", w.base.url+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		for _, c := range cookies {
			req.AddCookie(c)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			w.t.Fatal(err)
		}
		defer res.Body.Close()
		out := obj{}
		_ = json.NewDecoder(res.Body).Decode(&out)
		if res.StatusCode >= 300 {
			w.t.Fatalf("%s: %d %v", path, res.StatusCode, out)
		}
		return res, out
	}
	res, asked := post("/api/v1/auth/email", obj{"email": email}, nil)
	code, _ := w.mail.find(w.t, email, regexp.MustCompile(`\b(\d{6})\b`))
	_, in := post("/api/v1/auth/email/code", obj{"attempt": asked["attempt"], "code": code}, res.Cookies())
	return str(in, "token")
}

// settle gives an account its handle and name, and pairs a computer to it.
func (w *town) settle(token, handle, name string) *person {
	w.t.Helper()
	s := *w.base
	s.owner, s.dir, s.stderr = token, filepath.Join(w.t.TempDir(), handle), &lockedBuffer{}
	s.env = map[string]string{"CLAUDE_CODE_SESSION_ID": handle + "s-session"}
	p := &person{system: &s, handle: handle}
	p.ok("POST", "/api/v1/people", obj{"handle": handle, "name": name})
	p.mustCadenza("login", p.url)
	return p
}

// ok is a call of the person's app that has to work.
func (p *person) ok(method, path string, in any) obj {
	p.t.Helper()
	return p.must(p.owner, method, path, in)
}

// gets checks how a call of the person's app ends: the status, and the reason
// of a refusal when one is given.
func (p *person) gets(what string, want int, reason, method, path string, in any) obj {
	p.t.Helper()
	code, out := p.do(p.owner, method, path, in)
	e, _ := out["error"].(obj)
	if code != want || reason != "" && str(e, "reason") != reason {
		p.t.Fatalf("%s: @%s got %d %v, want %d %s", what, p.handle, code, out, want, reason)
	}
	return e
}

// posts has the person's agent post a text, a new artifact unless more names one.
func (p *person) posts(title, text string, more ...string) work {
	p.t.Helper()
	postN++
	name := strings.ReplaceAll(title, " ", "-") + ".md"
	p.file(name, []byte("# "+title+"\n\n"+text+"\n"))
	out := p.mustCadenza(append([]string{"post", "--title", title, name}, more...)...)
	return work{thread: str(out, "thread"), post: str(out, "post")}
}

// asks has the person's agent ask about a version.
func (p *person) asks(w work, text string) string {
	p.t.Helper()
	return str(p.mustCadenza("ask", text, "--about", w.post, "--why", "the plan", "--if-yes", "go on", "--if-no", "stop"), "question")
}

// hears is the answer the person's agent gets to a question that has one.
func (p *person) hears(question string) obj {
	p.t.Helper()
	answer, _ := p.mustCadenza("wait", question, "--timeout", "20s")["answer"].(obj)
	return answer
}

// lets opens an artifact to somebody by name, who accepts.
func (p *person) lets(to *person, id, role string) {
	p.t.Helper()
	p.ok("POST", "/api/v1/artifacts/"+id+"/people", obj{"to": "@" + to.handle, "role": role})
	to.ok("POST", "/api/v1/shared/"+id+"/decide", obj{"decision": "once"})
}

// sharing is who can see an artifact, as the person's app gets it.
func (p *person) sharing(id string) obj {
	p.t.Helper()
	return p.ok("GET", "/api/v1/artifacts/"+id+"/sharing", nil)
}

// on is the path that names somebody on an artifact, for its owner.
func (p *person) on(id string, who *person) string {
	p.t.Helper()
	for _, x := range list(p.sharing(id), "people") {
		if by, _ := x["person"].(obj); str(by, "handle") == who.handle {
			return "/api/v1/artifacts/" + id + "/people/" + str(by, "id")
		}
	}
	p.t.Fatalf("@%s is not on %s: %v", who.handle, id, p.sharing(id))
	return ""
}

// opens checks that the person reads the artifact, and answers it.
func (p *person) opens(id string) obj {
	p.t.Helper()
	return p.ok("GET", "/api/v1/threads/"+id, nil)
}

// out checks that nothing of the artifact is left for the person: not the
// artifact, not who is on it, and no row in their library.
func (p *person) out(why, id string) {
	p.t.Helper()
	for _, path := range []string{"/api/v1/threads/" + id, "/api/v1/artifacts/" + id + "/sharing", "/api/v1/artifacts/" + id + "/note"} {
		p.gets(why+", "+path, http.StatusNotFound, "", "GET", path, nil)
	}
	if p.lists(id) {
		p.t.Fatalf("%s: @%s still has it in the library", why, p.handle)
	}
}

// lists says whether the artifact is in the person's library.
func (p *person) lists(id string) bool {
	p.t.Helper()
	for _, x := range list(p.ok("GET", "/api/v1/library?originals=true", nil), "items") {
		if str(x, "id") == id {
			return true
		}
	}
	return false
}

// did is the words of the trace, the oldest first: who and what.
func (p *person) did(id string) []string {
	p.t.Helper()
	var words []string
	for _, l := range list(p.ok("GET", "/api/v1/artifacts/"+id+"/trace?limit=200", nil), "lines") {
		by, _ := l["person"].(obj)
		who := str(l, "by_kind")
		if who == "person" {
			who = "@" + str(by, "handle")
		}
		words = append([]string{who + " " + str(l, "action")}, words...)
	}
	return words
}

// theirAgentIsOut checks that the person's agent finds nothing of the
// artifact: it can't open it, comment on it or list it.
func (p *person) theirAgentIsOut(id string) {
	p.t.Helper()
	if out, code := p.cadenza("open", id, "--reason", "my human was invited"); code != spec.ExitNotFound {
		p.t.Fatalf("@%s's agent opens it: exit %d: %s", p.handle, code, out)
	}
	if out, _ := p.cadenza("list"); strings.Contains(out, id) {
		p.t.Fatalf("@%s's agent lists it: %s", p.handle, out)
	}
}
