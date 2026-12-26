package sharing

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

type brokenMailer struct{ Mailer }

func (brokenMailer) Send(context.Context, account.Mail) error { panic("private mail") }

func TestMailPanicIsLoggedAfterTheReply(t *testing.T) {
	var out bytes.Buffer
	s := NewService(Deps{Mailer: brokenMailer{}, Log: slog.New(slog.NewTextHandler(&out, nil))})
	s.mailTo(t.Context(), delivered{mail: &account.Mail{}})
	s.FinishMail()
	if out.Len() == 0 || strings.Contains(out.String(), "private mail") {
		t.Fatalf("mail log: %q", out.String())
	}
}

func TestRestoredCheckReturnsWorkerPanicToCaller(t *testing.T) {
	s := NewService(Deps{Clock: kernel.SystemClock{}})
	s.down = func(string) bool { panic("check failed") }
	defer func() {
		if got := recover(); got != "check failed" {
			t.Fatalf("caller recovered %v", got)
		}
	}()
	s.askRestored(t.Context(), []sharingdomain.Sent{{TakenDown: true, Link: "https://example.test"}})
}
