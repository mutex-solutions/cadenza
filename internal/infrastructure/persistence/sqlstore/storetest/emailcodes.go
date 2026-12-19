package storetest

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// emailCode is a live attempt for addr that expires ten minutes after t0.
func emailCode(attempt, link, addr string) *access.EmailCode {
	return &access.EmailCode{AttemptHash: attempt, LinkHash: link, Purpose: access.CodeSignin, Email: addr, Account: owner,
		CodeHash: "c-" + attempt, BindingHash: "b", Data: []byte(`{}`), CreatedAt: t0, ExpiresAt: t0.Add(10 * time.Minute)}
}

// testEmailCodes: an attempt is counted before each check and capped, used
// once by its code or its link, retired by a newer one, and deleted once it
// expired or ended, also when requests race (testEmailCodeRaces).
func testEmailCodes(t *testing.T, s Store) {
	a := s.Access()
	must(t, a.CreateEmailCode(ctx, emailCode("a1", "l1", "me@example.com")))
	_, err := a.TryEmailCode(ctx, "a1", access.CodeOwnerSetup, t0, 5)
	wantNotFound(t, err) // another purpose
	for i := 1; i <= 2; i++ {
		got, err := a.TryEmailCode(ctx, "a1", access.CodeSignin, t0, 2)
		must(t, err)
		if got.Tries != i || got.CodeHash != "c-a1" || got.Account != owner || got.Email != "me@example.com" || string(got.Data) != `{}` {
			t.Fatalf("try %d = %+v", i, got)
		}
	}
	_, err = a.TryEmailCode(ctx, "a1", access.CodeSignin, t0, 2)
	wantNotFound(t, err) // the cap
	_, err = a.TakeEmailLink(ctx, "l1", access.CodeSignin, t0, 2)
	wantNotFound(t, err) // a locked attempt's link is dead too
	testEmailCodeEnds(t, a)
	testEmailCodeRaces(t, s)
}

// testEmailCodeEnds: the code ends the link and the link the code; a newer
// attempt retires older ones of the address; the sweep deletes the rest.
func testEmailCodeEnds(t *testing.T, a access.Store) {
	t.Helper()
	must(t, a.CreateEmailCode(ctx, emailCode("a2", "l2", "me@example.com")))
	_, err := a.TryEmailCode(ctx, "a2", access.CodeSignin, t0.Add(10*time.Minute), 5)
	wantNotFound(t, err) // expired
	if ok, err := a.UseEmailCode(ctx, "a2", t0); err != nil || !ok {
		t.Fatalf("use = %v %v", ok, err)
	}
	if ok, err := a.UseEmailCode(ctx, "a2", t0); err != nil || ok {
		t.Fatalf("used twice = %v %v", ok, err)
	}
	_, err = a.TakeEmailLink(ctx, "l2", access.CodeSignin, t0, 5)
	wantNotFound(t, err) // the code ended the link

	must(t, a.CreateEmailCode(ctx, emailCode("a3", "l3", "me@example.com")))
	got, err := a.TakeEmailLink(ctx, "l3", access.CodeSignin, t0, 5)
	if err != nil || got.AttemptHash != "a3" || got.UsedAt == nil {
		t.Fatalf("take link = %+v %v", got, err)
	}
	_, err = a.TryEmailCode(ctx, "a3", access.CodeSignin, t0, 5)
	wantNotFound(t, err) // the link ended the code

	must(t, a.CreateEmailCode(ctx, emailCode("a4", "l4", "me@example.com")))
	must(t, a.CreateEmailCode(ctx, emailCode("a5", "l5", "you@example.com")))
	must(t, a.RetireEmailCodes(ctx, "me@example.com", access.CodeSignin, t0))
	_, err = a.TryEmailCode(ctx, "a4", access.CodeSignin, t0, 5)
	wantNotFound(t, err)
	if _, err := a.TryEmailCode(ctx, "a5", access.CodeSignin, t0, 5); err != nil {
		t.Fatalf("another address's attempt was retired: %v", err)
	}
	n, err := a.DeleteOldEmailCodes(ctx, t0)
	if err != nil || n != 4 {
		t.Fatalf("deleted %d ended attempts, %v; want 4", n, err)
	}
	if n, err := a.DeleteOldEmailCodes(ctx, t0.Add(10*time.Minute)); err != nil || n != 1 {
		t.Fatalf("deleted %d expired attempts, %v; want 1", n, err)
	}
}

// codeMail keeps the emails a Signin sends.
type codeMail struct {
	mu   sync.Mutex
	last access.Mail
}

func (m *codeMail) Configured() bool { return true }

func (m *codeMail) Send(_ context.Context, mail access.Mail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.last = mail
	return nil
}

func (m *codeMail) code(t *testing.T) string {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, f := range strings.Fields(m.last.Text) {
		if len(f) == 6 && strings.Trim(f, "0123456789") == "" {
			return f
		}
	}
	t.Fatalf("no code in %q", m.last.Text)
	return ""
}

// testEmailCodeRaces: wrong codes sent at once never get more than
// EmailCodeTries checks, and the right code sent at once signs in once. On
// Postgres these really run in parallel; on SQLite they serialize on its
// one writer.
func testEmailCodeRaces(t *testing.T, s Store) {
	mail := &codeMail{}
	sg := access.NewSignin(access.SigninDeps{Store: s.Access(), Clock: kernel.NewFakeClock(t0), Mailer: mail,
		BaseURL: "https://cadenza.test", OwnerEmail: "owner@example.com"})
	c := access.Client{IP: "203.0.113.7", Binding: "cookie"}
	sent, err := sg.SetupEmailLink(ctx, c, "owner@example.com")
	must(t, err)
	right := mail.code(t)
	wrong := "000000"
	if right == wrong {
		wrong = "111111"
	}
	errs := make([]error, raceCalls)
	parallel(func(i int) { _, errs[i] = sg.TakeSetupCode(ctx, c, sent.Attempt, wrong) })
	for i, err := range errs {
		if !kernel.Is(err, kernel.KindUnauthorized) && !kernel.Is(err, kernel.KindForbidden) {
			t.Fatalf("wrong code %d: %v", i, err)
		}
	}
	if _, err := sg.TakeSetupCode(ctx, c, sent.Attempt, right); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("the right code after %d wrong ones at once: %v", raceCalls, err)
	}
	if got, err := s.Access().TryEmailCode(ctx, kernel.HashSecret(sent.Attempt), access.CodeOwnerSetup, t0, raceCalls*2); err != nil ||
		got.Tries != access.EmailCodeTries+1 {
		t.Fatalf("%d codes were checked at once, want %d: %+v %v", raceCalls, access.EmailCodeTries, got, err)
	}

	sent, err = sg.SetupEmailLink(ctx, c, "owner@example.com")
	must(t, err)
	right = mail.code(t)
	emails := make([]string, raceCalls)
	parallel(func(i int) { emails[i], errs[i] = sg.TakeSetupCode(ctx, c, sent.Attempt, right) })
	wins := 0
	for i, err := range errs {
		switch {
		case err == nil && emails[i] == "owner@example.com":
			wins++
		case !kernel.Is(err, kernel.KindUnauthorized):
			t.Fatalf("right code %d: %q %v", i, emails[i], err)
		}
	}
	if wins != 1 {
		t.Fatalf("the right code worked %d times at once, want once", wins)
	}
}
