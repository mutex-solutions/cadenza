package access

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Codes are six digits, every value possible, from the CSPRNG.
func TestNewEmailCodeIsSixDigits(t *testing.T) {
	seen := map[string]bool{}
	for range 2000 {
		c := newEmailCode()
		if len(c) != 6 || normalizeEmailCode(c) != c {
			t.Fatalf("code %q", c)
		}
		seen[c] = true
	}
	if len(seen) < 1990 {
		t.Fatalf("only %d different codes in 2000", len(seen))
	}
}

// A typed or pasted code keeps its digits; anything else is not a code.
func TestNormalizeEmailCode(t *testing.T) {
	for in, want := range map[string]string{
		"123456": "123456", " 123 456 ": "123456", "123-456": "123456", "\t012345": "012345",
		"12345": "", "1234567": "", "12345a": "", "١٢٣٤٥٦": "", "": "",
	} {
		if got := normalizeEmailCode(in); got != want {
			t.Errorf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

// The stored form depends on the attempt and the purpose, so a copy of the
// table can't be searched for a code without the attempt id.
func TestEmailCodeHashIsKeyedByTheAttempt(t *testing.T) {
	h := emailCodeHash("attempt-1", CodeSignin, "123456")
	for _, other := range []string{emailCodeHash("attempt-2", CodeSignin, "123456"), emailCodeHash("attempt-1", CodeOwnerSetup, "123456"),
		emailCodeHash("attempt-1", CodeSignin, "123457"), kernel.HashSecret("123456")} {
		if other == h {
			t.Fatal("the stored form does not depend on everything it should")
		}
	}
	if h != emailCodeHash("attempt-1", CodeSignin, "123456") {
		t.Fatal("the stored form is not stable")
	}
}

// outMail is a Mailer that hands each email to a channel.
type outMail struct {
	got  chan Mail
	fail error
}

func (m *outMail) Configured() bool { return true }

func (m *outMail) Send(_ context.Context, mail Mail) error {
	m.got <- mail
	return m.fail
}

// While RunMail runs, emails are sent from the queue, the ones for nobody
// are dropped, and failures are reported; without it they are sent at once.
func TestOutboxSendsOffTheRequest(t *testing.T) {
	m := &outMail{got: make(chan Mail, 4), fail: errors.New("smtp down")}
	s := NewSignin(SigninDeps{Clock: kernel.NewFakeClock(time.Unix(1000, 0)), Mailer: m})
	if err := s.mail(context.Background(), Mail{To: "now@example.com"}, true); !errors.Is(err, m.fail) {
		t.Fatalf("without RunMail: %v", err)
	}
	if got := <-m.got; got.To != "now@example.com" {
		t.Fatalf("sent %+v", got)
	}
	ctx, stop := context.WithCancel(context.Background())
	failed := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.RunMail(ctx, func(err error) { failed <- err })
	}()
	for !s.out.running.Load() {
		runtime.Gosched()
	}
	if err := s.mail(context.Background(), Mail{To: "nobody@example.com"}, false); err != nil {
		t.Fatal(err)
	}
	if err := s.mail(context.Background(), Mail{To: "queued@example.com"}, true); err != nil {
		t.Fatal(err)
	}
	if got := <-m.got; got.To != "queued@example.com" {
		t.Fatalf("sent %+v, want only the real email", got)
	}
	if err := <-failed; !errors.Is(err, m.fail) {
		t.Fatalf("failure = %v", err)
	}
	stop()
	<-done
}
