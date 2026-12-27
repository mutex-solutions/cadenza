package app

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// slowMail holds each email until released.
type slowMail struct{ started, release chan struct{} }

func (slowMail) Enabled() bool { return true }

func (m slowMail) Send(context.Context, account.Mail) error {
	close(m.started)
	<-m.release
	return nil
}

// An email about something shared leaves behind the answer; a server that
// stops waits until it is out.
func TestRunWaitsForTheEmailsStillGoingOut(t *testing.T) {
	for _, how := range []string{"shutdown", "serve error", "writer lost"} {
		t.Run(how, func(t *testing.T) { waitForMail(t, how) })
	}
}

func waitForMail(t *testing.T, how string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e := testkit.New(t)
	ana, _ := e.Public(t)
	e.Handle(t, ana, "ana")
	e.Person(t, "bao")
	_, agent := e.Session(t, e.Machine(t, "vm"), "session-1")
	file := e.UploadAs(t, agent, "a.png", media.TypePNG, []byte("pixels"))
	out, err := e.Library.Show(ctx, agent, library.ShowInput{Title: "Plan", Summary: "text", RetryID: "r_1",
		Attachments: []library.AttachmentInput{{File: &file}}})
	if err != nil {
		t.Fatal(err)
	}
	mail := slowMail{started: make(chan struct{}), release: make(chan struct{})}
	s := newServer(t)
	s.sharing = sharing.NewService(sharing.Deps{Store: e.Store.Sharing(), Artifacts: e.Library, Files: e.Files, Renderer: testkit.Markdown{},
		Mailer: mail, Accounts: e.Accounts, Clock: e.Clock, Publisher: e.Bus, BaseURL: "https://cadenza.test"})
	failed := errors.New(how)
	lost := make(chan error, 1)
	s.writerLost = lost
	l, serving := newQueueListener(), make(chan struct{})
	s.serve = func(srv *http.Server, _ func()) error {
		close(serving)
		return srv.Serve(l)
	}
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	await(t, serving, "server did not start serving")
	if _, err := s.sharing.Send(ctx, ana, out.ThreadID, sharing.SendInput{To: "@bao"}); err != nil {
		t.Fatal(err)
	}
	await(t, mail.started, "no email went out")
	switch how {
	case "serve error":
		l.Close()
	case "writer lost":
		lost <- failed
	default:
		cancel()
	}
	select {
	case err := <-done:
		close(mail.release)
		t.Fatalf("Run returned while an email was going out: %v", err)
	case <-time.After(200 * time.Millisecond): // only a server that doesn't wait is quicker
	}
	close(mail.release)
	err = <-done
	if how == "shutdown" && err != nil || how == "writer lost" && !errors.Is(err, failed) || how == "serve error" && err == nil {
		t.Fatalf("Run: %v", err)
	}
}
