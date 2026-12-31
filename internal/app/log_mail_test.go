// What the log says when the mail server takes no email.

package app

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/textproto"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const (
	peopleDomain = "made-up-people.example.com"
	mailWords    = "made-up-refusal"
)

// logLines keeps a server's whole log; await waits for lines still to come.
type logLines struct {
	mu   sync.Mutex
	b    bytes.Buffer
	more chan struct{} // closed at the next line
}

func (l *logLines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.more != nil {
		close(l.more)
		l.more = nil
	}
	return l.b.Write(p)
}

// await returns the log once it has text n times.
func (l *logLines) await(t *testing.T, text string, n int) string {
	t.Helper()
	late := time.After(20 * time.Second)
	for {
		l.mu.Lock()
		all := l.b.String()
		if l.more == nil {
			l.more = make(chan struct{})
		}
		more := l.more
		l.mu.Unlock()
		if strings.Count(all, text) >= n {
			return all
		}
		select {
		case <-more:
		case <-late:
			t.Fatalf("the log has %q %d times, want %d:\n%s", text, strings.Count(all, text), n, all)
		}
	}
}

// refusingServer is a mail server that refuses at one step, with the address
// in its words.
func refusingServer(t *testing.T, step string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go refuseAt(c, step)
		}
	}()
	return ln.Addr().String()
}

func refuseAt(c net.Conn, step string) {
	defer c.Close()
	in := textproto.NewReader(bufio.NewReader(c))
	about := "<somebody@" + peopleDomain + ">"
	answer := func(at, ok string) {
		if at == step {
			ok = "550-5.7.1 " + mailWords + " " + about + "\r\n550 " + mailWords + " for " + peopleDomain
		}
		_, _ = io.WriteString(c, ok+"\r\n")
	}
	answer("greeting", "220 ready")
	for {
		line, err := in.ReadLine()
		if err != nil {
			return
		}
		switch verb, rest, _ := strings.Cut(strings.ToUpper(line), " "); verb {
		case "EHLO", "HELO":
			answer("hello", "250-ready\r\n250 AUTH PLAIN")
		case "AUTH":
			answer("sign-in", "235 ok")
		case "MAIL":
			answer("sender", "250 ok")
		case "RCPT":
			about = strings.ToLower(strings.TrimPrefix(rest, "TO:"))
			answer("address", "250 ok")
		case "DATA":
			answer("message", "354 go on")
			if step == "message" {
				continue
			}
			if _, err := in.ReadDotBytes(); err != nil {
				return
			}
			answer("end", "250 kept")
		case "QUIT":
			return
		default:
			answer("", "250 ok")
		}
	}
}

// loggedServer runs a server that logs everything into the lines it returns.
func loggedServer(t *testing.T, vars map[string]string) (*Server, *logLines) {
	t.Helper()
	dir := t.TempDir()
	all := map[string]string{"CADENZA_DATA_DIR": dir, "CADENZA_DISCOVERY": "off", "CADENZA_UPDATE_CHECK": "off", "CADENZA_PUSH_RELAY": "off",
		"CADENZA_SMTP_FROM": "Cadenza <cadenza@example.com>"}
	for k, v := range vars {
		all[k] = v
	}
	cfg, err := LoadConfig(env(all))
	if err != nil {
		t.Fatal(err)
	}
	migrated.File(t, filepath.Join(dir, "cadenza.db"))
	logs := &logLines{}
	s, err := New(t.Context(), cfg, "test", slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	l, serving := newQueueListener(), make(chan struct{})
	s.serve = func(srv *http.Server, _ func()) error {
		close(serving)
		return srv.Serve(l)
	}
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	t.Cleanup(func() {
		stop()
		if err := <-done; err != nil {
			t.Errorf("the server ended with %v", err)
		}
		s.Close()
	})
	await(t, serving, "server did not start serving")
	return s, logs
}

// Every kind of email, refused at every step: the log says which email, at
// which step and with which code, and nothing about whom it was for.
func TestTheLogSaysWhyAnEmailFailedAndNotForWhom(t *testing.T) {
	for step, says := range map[string]string{
		"greeting": "connecting to the mail server failed",
		"hello":    "the mail server refused the sign-in",
		"sign-in":  "the mail server refused the sign-in",
		"sender":   "the mail server refused the sender",
		"address":  "the mail server refused the address",
		"message":  "the mail server refused the message",
		"end":      "the mail server refused the message",
	} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			smtp := "smtp://someone:made-up@" + refusingServer(t, step)
			// The first run's code goes to the owner a setting names.
			fresh, setup := loggedServer(t, map[string]string{"CADENZA_SMTP_URL": smtp, "CADENZA_OWNER_EMAIL": "owner@example.com"})
			queued(t, func() error {
				_, err := fresh.signinSvc.SetupEmailLink(t.Context(), access.Client{Binding: "made-up-browser"}, "owner@example.com")
				return err
			})
			first := setup.await(t, "sending a sign-in email failed", 1)
			if _, line, _ := strings.Cut(first, "sending a sign-in email failed"); strings.Contains(line, "owner@example.com") {
				t.Errorf("the line about the first code names its address:\n%s", first)
			}
			s, logs := loggedServer(t, map[string]string{"CADENZA_SMTP_URL": smtp, "CADENZA_MODE": "public", "CADENZA_SIGNUP": "open", "CADENZA_SHARE_HOSTS_LOOPBACK": "1"})
			sendEveryKind(t, s)
			s.sharing.FinishMail()
			all := logs.await(t, "sending a sign-in email failed", 3)
			for line, n := range map[string]int{
				"sending an invite email failed":                                   1,
				"sending the email about a removed @name failed":                   1,
				"sending an email about something shared failed":                   6,
				"emailing the admins about a report failed":                        2,
				"emailing the admins about new reports failed":                     1,
				"emailing the account about a takedown failed":                     1,
				"emailing the reporter and the admins about a counter-notice fail": 1,
			} {
				if got := strings.Count(all, line); got != n {
					t.Errorf("%q is there %d times, want %d", line, got, n)
				}
			}
			for line := range strings.Lines(all) {
				if (strings.Contains(line, "email failed") || strings.Contains(line, "emailing") || strings.Contains(line, "shared failed")) &&
					(!strings.Contains(line, says) || !strings.Contains(line, "550")) {
					t.Errorf("want %q and the code in %s", says, line)
				}
			}
			for _, words := range []string{peopleDomain, mailWords, "5.7.1", "made-up"} {
				for line := range strings.Lines(first + all) {
					if strings.Contains(line, words) {
						t.Errorf("%q is in the log: %s", words, line)
					}
				}
			}
		})
	}
}

// queued asks for a sign-in email until the server takes it. Until the job
// that sends them has begun, whoever asks hears of a refusal instead.
func queued(t *testing.T, ask func() error) {
	t.Helper()
	for range 5 {
		err := ask()
		if err == nil {
			return
		}
		if !strings.HasPrefix(err.Error(), "smtp: ") {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the server queues no sign-in email")
}

// sendEveryKind has a Public server send one of each of its emails, except the
// first run's: four about signing in, two from the admins, six about something
// shared and six about reports.
func sendEveryKind(t *testing.T, s *Server) {
	t.Helper()
	ctx, at := t.Context(), func(who string) string { return who + "@" + peopleDomain }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range []account.Account{{ID: "o_admin", Role: account.RoleOwner, Email: at("admin")}, {ID: "o_ana", Role: account.RoleMember, Email: at("ana")},
		{ID: "o_bao", Role: account.RoleMember, Email: at("bao")}, {ID: "o_chi", Role: account.RoleMember, Email: at("chi")}} {
		a.CreatedAt = time.Now()
		must(s.store.Account().CreateAccount(ctx, &a))
	}
	people := func(id kernel.OwnerID, handle string) {
		_, err := s.sharing.SetPeople(ctx, id, sharing.PeopleInput{Handle: &handle})
		must(err)
	}
	people("o_ana", "ana")
	people("o_bao", "bao")
	people("o_chi", "chi")
	browser := access.Client{Binding: "made-up-browser", IP: "203.0.113.9"}

	queued(t, func() error {
		_, err := s.signinSvc.EmailLink(ctx, browser, at("ana"), "")
		return err
	})
	must(s.signinSvc.ApprovedByCode(ctx, access.CodeApproval{Account: "o_ana", Device: "made-up phone"}))
	invited, err := s.accounts.Invite(ctx, "o_admin", account.InviteInput{Email: at("dan")})
	must(err)
	must(s.signinSvc.InviteEmailLink(ctx, browser, invited.Link[strings.LastIndex(invited.Link, "/")+1:]))
	// Its sender hears of it at once, so the log has no line.
	if err := s.signinSvc.SetEmail(ctx, "o_chi", at("other")); err == nil || strings.Contains(err.Error(), peopleDomain) {
		t.Errorf("a failed address check says %v", err)
	}
	must(s.accounts.RemoveHandle(ctx, "o_admin", "o_chi", "chi"))

	made, err := s.library.NewPage(ctx, "o_ana", library.UploadArtifactInput{Title: "made-up title"}, "bug-fix", []byte(`{"symptom":"x","cause":"y"}`))
	must(err)
	id := made.ArtifactID
	here, err := s.sharing.PublishHere(ctx, "o_ana")
	must(err)
	page, err := s.sharing.Publish(ctx, "o_ana", id, sharing.PublishInput{HostID: here.ID})
	must(err)
	for _, to := range []string{"@bao", at("eva")} {
		_, err := s.sharing.Give(ctx, library.Caller{Account: "o_ana"}, id, sharing.GiveInput{To: to, Role: librarydomain.RoleView})
		must(err)
		_, err = s.sharing.Send(ctx, "o_ana", id, sharing.SendInput{To: to})
		must(err)
		_, err = s.sharing.TellPage(ctx, "o_ana", page.ID, sharing.PageTellInput{To: to})
		must(err)
	}

	report := func(url string) string {
		out, err := s.legal.Report(ctx, legal.ReportInput{URL: url, Reason: legal.ReasonOther, Name: "made-up name", Email: at("kim"), Details: "made-up"})
		must(err)
		return out.ID
	}
	first := report(page.Link)
	report(page.Link)
	s.legal.FinishMail(ctx)
	s.legal.AccountReported(ctx, "rp_sent", "o_bao")
	_, err = s.legal.Decide(ctx, first, legal.DecideReportInput{Action: "disable"})
	must(err)
	_, err = s.legal.Counter(ctx, first, legal.CounterInput{Name: "made-up name", Email: at("ana"), Address: "made-up street", Details: "made-up",
		GoodFaithMistake: true, ConsentJurisdiction: true, Signature: "made-up name"})
	must(err)
}
