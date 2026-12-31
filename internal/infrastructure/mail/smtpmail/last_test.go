package smtpmail

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// The last sending is told with its time, also one that never reached the
// mail server; and a later one takes its place.
func TestLastIsHowTheLastSendingWent(t *testing.T) {
	addr, _ := plainServer(t)
	m := mailerTo(t, "smtp://localhost:25", addr)
	works := m.dialFn
	away := errors.New("connection refused")
	letter := account.Mail{To: "a@example.com", Subject: "s", Text: "t"}
	if at, err := m.Last(); !at.IsZero() || err != nil {
		t.Fatalf("before the first: %v, %v", at, err)
	}
	for _, down := range []bool{false, true, false} {
		m.dialFn = works
		if down {
			m.dialFn = func(context.Context, string) (net.Conn, error) { return nil, away }
		}
		before := time.Now()
		sent := m.Send(context.Background(), letter)
		at, err := m.Last()
		if (sent != nil) != down || !errors.Is(err, sent) || at.Before(before) || at.After(time.Now()) {
			t.Fatalf("mail server away %v: sending said %v, last %v at %v", down, sent, err, at)
		}
	}
	if !m.Enabled() {
		t.Error("a mail server that was away counts as not set up")
	}
}

// What says nothing about the mail server isn't its last result: an address
// that is none, and somebody who left before the email was sent.
func TestLastLeavesOutWhatNeverWasASending(t *testing.T) {
	addr, _ := plainServer(t)
	m := mailerTo(t, "smtp://localhost:25", addr)
	if err := m.Send(context.Background(), account.Mail{To: "nobody", Subject: "s", Text: "t"}); err == nil {
		t.Fatal("sent to no address")
	}
	gone, leave := context.WithCancel(context.Background())
	leave()
	if err := m.Send(gone, account.Mail{To: "a@example.com", Subject: "s", Text: "t"}); err == nil {
		t.Fatal("sent for somebody who left")
	}
	if at, err := m.Last(); !at.IsZero() || err != nil {
		t.Fatalf("last %v at %v", err, at)
	}
	if _, failed := m.Counts(); failed != 2 {
		t.Errorf("%d failed", failed)
	}
}
