package storetest

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// emailCode is a live attempt for addr from client b that expires ten
// minutes after t0.
func emailCode(attempt, link, addr, b string) *access.EmailCode {
	return &access.EmailCode{AttemptHash: attempt, LinkHash: link, Purpose: access.CodeSignin, Email: addr, Account: owner,
		CodeHash: "c-" + attempt, BindingHash: b, Data: []byte(`{}`), CreatedAt: t0, ExpiresAt: t0.Add(10 * time.Minute)}
}

// testEmailCodes: an attempt is counted before each check and capped, used
// once by its code or its link (in the client that asked), retired only by
// the same client, one live per client, and deleted once it expired or
// ended; the guards and the races follow.
func testEmailCodes(t *testing.T, s Store) {
	a := s.Access()
	must(t, a.CreateEmailCode(ctx, emailCode("a1", "l1", "me@example.com", "b1")))
	if err := a.CreateEmailCode(ctx, emailCode("a1b", "l1b", "me@example.com", "b1")); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a second live attempt for one client: %v", err)
	}
	_, err := a.TryEmailCode(ctx, "a1", access.CodeOwnerSetup, t0, 5)
	wantNotFound(t, err) // another purpose
	for i := 1; i <= 2; i++ {
		got, err := a.TryEmailCode(ctx, "a1", access.CodeSignin, t0, 2)
		must(t, err)
		if got.Tries != i || got.CodeHash != "c-a1" || got.Account != owner || got.Email != "me@example.com" || got.BindingHash != "b1" {
			t.Fatalf("try %d = %+v", i, got)
		}
	}
	_, err = a.TryEmailCode(ctx, "a1", access.CodeSignin, t0, 2)
	wantNotFound(t, err) // the cap
	_, err = a.TakeEmailLink(ctx, "l1", access.CodeSignin, "b1", t0, 2)
	wantNotFound(t, err) // a locked attempt's link is dead too
	testEmailCodeAsked(t, a)
	testEmailCodeEnds(t, a)
	testEmailCodeGuards(t, a)
	testEmailCodeRaces(t, s)
}

// testEmailCodeAsked: only the same client asking for the same finds its
// live attempt, and only one from after the time given.
func testEmailCodeAsked(t *testing.T, a access.Store) {
	t.Helper()
	c := emailCode("asked", "asked-link", "asked@example.com", "b1")
	must(t, a.CreateEmailCode(ctx, c))
	asked := func(want bool, change func(*access.EmailCode), since time.Time) {
		t.Helper()
		like := *c
		change(&like)
		if got, err := a.EmailCodeAsked(ctx, &like, since); err != nil || got != want {
			t.Fatalf("asked for = %v %v, want %v", got, err, want)
		}
	}
	same, before := func(*access.EmailCode) {}, c.CreatedAt.Add(-time.Second)
	asked(true, same, before)
	asked(false, same, c.CreatedAt)
	asked(false, func(c *access.EmailCode) { c.Email = "else@example.com" }, before)
	asked(false, func(c *access.EmailCode) { c.Purpose = access.CodeInvite }, before)
	asked(false, func(c *access.EmailCode) { c.BindingHash = "b2" }, before)
	asked(false, func(c *access.EmailCode) { c.Data = []byte(`{"other":1}`) }, before)
	// Ending older attempts leaves the one that is found.
	must(t, a.RetireEmailCodes(ctx, c, before, t0))
	asked(true, same, before)
	live := func(attempt string, want bool) {
		t.Helper()
		if got, err := a.EmailCodeLive(ctx, attempt); err != nil || got != want {
			t.Fatalf("%s is live = %v %v, want %v", attempt, got, err, want)
		}
	}
	live("asked", true)
	live("nowhere", false)
	if ok, err := a.UseEmailCode(ctx, "asked", t0); err != nil || !ok {
		t.Fatalf("use = %v %v", ok, err)
	}
	asked(false, same, before)
	live("asked", false)
}

// testEmailCodeEnds: the code ends the link and the link the code; the link
// in another client leaves both; a newer attempt retires only its own
// client's; the sweep deletes the rest.
func testEmailCodeEnds(t *testing.T, a access.Store) {
	t.Helper()
	must(t, a.RetireEmailCodes(ctx, emailCode("", "", "me@example.com", "b1"), t0, t0))
	must(t, a.CreateEmailCode(ctx, emailCode("a2", "l2", "me@example.com", "b1")))
	_, err := a.TryEmailCode(ctx, "a2", access.CodeSignin, t0.Add(10*time.Minute), 5)
	wantNotFound(t, err) // expired
	if ok, err := a.UseEmailCode(ctx, "a2", t0); err != nil || !ok {
		t.Fatalf("use = %v %v", ok, err)
	}
	if ok, err := a.UseEmailCode(ctx, "a2", t0); err != nil || ok {
		t.Fatalf("used twice = %v %v", ok, err)
	}
	_, err = a.TakeEmailLink(ctx, "l2", access.CodeSignin, "b1", t0, 5)
	wantNotFound(t, err) // the code ended the link

	testAccountCodesEnd(t, a)

	must(t, a.CreateEmailCode(ctx, emailCode("a3", "l3", "me@example.com", "b1")))
	_, err = a.TakeEmailLink(ctx, "l3", access.CodeSignin, "b2", t0, 5)
	wantNotFound(t, err) // another browser
	if _, err := a.TryEmailCode(ctx, "a3", access.CodeSignin, t0, 5); err != nil {
		t.Fatalf("the link in another browser ended the code: %v", err)
	}
	got, err := a.TakeEmailLink(ctx, "l3", access.CodeSignin, "b1", t0, 5)
	if err != nil || got.AttemptHash != "a3" || got.UsedAt == nil {
		t.Fatalf("take link = %+v %v", got, err)
	}
	_, err = a.TryEmailCode(ctx, "a3", access.CodeSignin, t0, 5)
	wantNotFound(t, err) // the link ended the code

	must(t, a.CreateEmailCode(ctx, emailCode("a4", "l4", "me@example.com", "b1")))
	must(t, a.CreateEmailCode(ctx, emailCode("a5", "l5", "me@example.com", "b2")))
	must(t, a.RetireEmailCodes(ctx, emailCode("", "", "me@example.com", "b1"), t0, t0))
	_, err = a.TryEmailCode(ctx, "a4", access.CodeSignin, t0, 5)
	wantNotFound(t, err)
	if _, err := a.TryEmailCode(ctx, "a5", access.CodeSignin, t0, 5); err != nil {
		t.Fatalf("another client's attempt was retired: %v", err)
	}
	n, err := a.DeleteOldEmailCodes(ctx, t0)
	if err != nil || n != 7 {
		t.Fatalf("deleted %d ended attempts, %v; want 7", n, err)
	}
	if n, err := a.DeleteOldEmailCodes(ctx, t0.Add(10*time.Minute)); err != nil || n != 1 {
		t.Fatalf("deleted %d expired attempts, %v; want 1", n, err)
	}
}

// testAccountCodesEnd: every open attempt of one account ends, with its link,
// and no other account's.
func testAccountCodesEnd(t *testing.T, a access.Store) {
	t.Helper()
	other := emailCode("a_other", "l_other", "other@example.com", "b1")
	other.Account = "o_other"
	must(t, a.CreateEmailCode(ctx, other))
	must(t, a.CreateEmailCode(ctx, emailCode("a_own", "l_own", "me@example.com", "b1")))
	must(t, a.EndAccountEmailCodes(ctx, owner, t0))
	_, err := a.TryEmailCode(ctx, "a_own", access.CodeSignin, t0, 5)
	wantNotFound(t, err)
	_, err = a.TakeEmailLink(ctx, "l_own", access.CodeSignin, "b1", t0, 5)
	wantNotFound(t, err)
	if ok, err := a.UseEmailCode(ctx, "a_other", t0); err != nil || !ok {
		t.Fatalf("another account's code ended too: %v %v", ok, err)
	}
}

// testEmailCodeGuards: emails are counted per address and window; wrong
// codes per address over a day, a lockout is kept until cleared, and quiet
// guards are deleted.
func testEmailCodeGuards(t *testing.T, a access.Store) {
	t.Helper()
	const addr = "guard@example.com"
	for i, at := range []time.Time{t0, t0.Add(time.Minute), t0.Add(11 * time.Minute)} {
		n, since, err := a.CountEmailSent(ctx, addr, access.CodeSignin, at, at.Add(-10*time.Minute))
		want := []int{1, 2, 1}[i]
		wantSince := []time.Time{t0, t0, t0.Add(11 * time.Minute)}[i]
		if err != nil || n != want || !since.Equal(wantSince) {
			t.Fatalf("email %d counted %d since %v, %v; want %d since %v", i, n, since, err, want, wantSince)
		}
	}
	testEmailCodeLockout(t, a, addr)
}

// testEmailCodeLockout: wrong codes are counted over a day, a lockout is
// kept until cleared, and quiet guards and unowned log lines are deleted.
func testEmailCodeLockout(t *testing.T, a access.Store, addr string) {
	t.Helper()
	if until, err := a.EmailCodeLockedUntil(ctx, addr, access.CodeSignin); err != nil || !until.IsZero() {
		t.Fatalf("lock = %v %v", until, err)
	}
	week := 7 * 24 * time.Hour
	if f, l, err := a.CountEmailCodeFailure(ctx, addr, access.CodeSignin, t0, t0.Add(-24*time.Hour), t0.Add(-week)); err != nil || f != 1 || l != 0 {
		t.Fatalf("failure = %d %d %v", f, l, err)
	}
	if f, _, err := a.CountEmailCodeFailure(ctx, addr, access.CodeSignin, t0.Add(25*time.Hour), t0.Add(time.Hour), t0.Add(-week)); err != nil || f != 1 {
		t.Fatalf("an old failure was not forgotten: %d %v", f, err)
	}
	must(t, a.LockEmailCodes(ctx, addr, access.CodeSignin, t0.Add(time.Hour)))
	if until, err := a.EmailCodeLockedUntil(ctx, addr, access.CodeSignin); err != nil || !until.Equal(t0.Add(time.Hour)) {
		t.Fatalf("lock = %v %v", until, err)
	}
	if f, l, err := a.CountEmailCodeFailure(ctx, addr, access.CodeSignin, t0.Add(25*time.Hour), t0.Add(time.Hour), t0.Add(-week)); err != nil || f != 1 || l != 1 {
		t.Fatalf("after a lockout = %d %d %v", f, l, err)
	}
	if until, err := a.EmailCodeLockedUntil(ctx, addr, access.CodeOwnerSetup); err != nil || !until.IsZero() {
		t.Fatalf("another purpose is locked: %v %v", until, err)
	}
	testLockoutDecay(t, a, addr)
	testEmailCodeSweep(t, a, addr)
}

// testLockoutDecay: a quiet week after the lockout ended makes the next
// lockout a first one again.
func testLockoutDecay(t *testing.T, a access.Store, addr string) {
	t.Helper()
	week := 7 * 24 * time.Hour
	quiet := t0.Add(25*time.Hour + week + time.Minute)
	if f, l, err := a.CountEmailCodeFailure(ctx, addr, access.CodeSignin, quiet, quiet.Add(-24*time.Hour), quiet.Add(-week)); err != nil || f != 1 || l != 0 {
		t.Fatalf("after a quiet week = %d %d %v", f, l, err)
	}
}

// testEmailCodeSweep: a cleared guard is quiet and the sweep deletes it,
// with the log lines written for nobody.
func testEmailCodeSweep(t *testing.T, a access.Store, addr string) {
	t.Helper()
	must(t, a.ClearEmailCodeFailures(ctx, addr, access.CodeSignin))
	if until, err := a.EmailCodeLockedUntil(ctx, addr, access.CodeSignin); err != nil || !until.IsZero() {
		t.Fatalf("cleared lock = %v %v", until, err)
	}
	later := t0.Add(50 * time.Hour)
	week := 7 * 24 * time.Hour
	if n, err := a.DeleteQuietEmailCodeGuards(ctx, later, later.Add(-10*time.Minute), later.Add(-24*time.Hour), later.Add(-week)); err != nil || n != 0 {
		t.Fatalf("deleted %d guards with a recent wrong code, %v", n, err)
	}
	// A guard of a made-up address that was locked goes after a quiet week too.
	must(t, a.LockEmailCodes(ctx, "made-up@example.com", access.CodeSignin, t0.Add(time.Hour)))
	_, _, err := a.CountEmailCodeFailure(ctx, "made-up@example.com", access.CodeSignin, t0, t0.Add(-24*time.Hour), t0.Add(-week))
	must(t, err)
	must(t, a.LockEmailCodes(ctx, "made-up@example.com", access.CodeSignin, t0.Add(time.Hour)))
	later = t0.Add(25*time.Hour + 2*week)
	if n, err := a.DeleteQuietEmailCodeGuards(ctx, later, later.Add(-10*time.Minute), later.Add(-24*time.Hour), later.Add(-week)); err != nil || n != 2 {
		t.Fatalf("deleted %d quiet guards, %v; want both", n, err)
	}
	must(t, a.AppendSecurity(ctx, &access.SecurityEntry{ID: "sl_nobody", At: t0, Kind: access.LogSigninFailed}))
	if n, err := a.DeleteUnownedSecurityLog(ctx); err != nil || n != 1 {
		t.Fatalf("deleted %d unowned log lines, %v", n, err)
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

// testEmailCodeRaces: on Postgres these really run in parallel; on SQLite
// they serialize on its one writer.
func testEmailCodeRaces(t *testing.T, s Store) {
	t.Helper()
	testIssueRace(t, s)
	testIssueCheckRace(t, s)
	testFailureCountRace(t, s)
	testCodeCheckRace(t, s)
}

// testIssueRace: one client issuing at once (retire, then insert) leaves
// exactly one live attempt; the others conflict and change nothing.
func testIssueRace(t *testing.T, s Store) {
	t.Helper()
	a := s.Access()
	errs := make([]error, raceCalls)
	parallel(func(i int) {
		errs[i] = a.InTx(ctx, func(r access.Repo) error {
			if err := r.RetireEmailCodes(ctx, emailCode("", "", "race@example.com", "race"), t0, t0); err != nil {
				return err
			}
			return r.CreateEmailCode(ctx, emailCode(fmt.Sprintf("ra%d", i), fmt.Sprintf("rl%d", i), "race@example.com", "race"))
		})
	})
	live := 0
	for i, err := range errs {
		if err != nil && !kernel.Is(err, kernel.KindConflict) {
			t.Fatalf("issue %d: %v", i, err)
		}
		if _, err := a.TryEmailCode(ctx, fmt.Sprintf("ra%d", i), access.CodeSignin, t0, raceCalls); err == nil {
			live++
		}
	}
	if live != 1 {
		t.Fatalf("%d live attempts for one client after issuing at once, want 1", live)
	}
}

// testIssueCheckRace: one browser asking again (Resend) while codes and its
// link are being checked never deadlocks: every call ends with a refusal a
// person can act on, never an internal error.
func testIssueCheckRace(t *testing.T, s Store) {
	t.Helper()
	mail := &codeMail{}
	sg := access.NewSignin(access.SigninDeps{Store: s.Access(), Clock: kernel.NewFakeClock(t0), Mailer: mail,
		BaseURL: "https://cadenza.test", OwnerEmail: "resend@example.com", Local: localMode})
	c := access.Client{IP: "203.0.113.7", Binding: "cookie-r"}
	sent, err := sg.SetupEmailLink(ctx, c, "resend@example.com")
	must(t, err)
	errs := make([]error, raceCalls)
	parallel(func(i int) {
		switch i % 3 {
		case 0:
			_, errs[i] = sg.SetupEmailLink(ctx, c, "resend@example.com")
		case 1:
			_, errs[i] = sg.TakeSetupCode(ctx, c, sent.Attempt, "000000")
		default:
			_, errs[i] = sg.TakeSetupEmail(ctx, c, "not-the-link")
		}
	})
	for i, err := range errs {
		if err != nil && !kernel.Is(err, kernel.KindUnauthorized) && !kernel.Is(err, kernel.KindRateLimited) {
			t.Fatalf("call %d (kind %d) while asking again: %v", i, i%3, err)
		}
	}
}

// testFailureCountRace: wrong codes at once are each counted.
func testFailureCountRace(t *testing.T, s Store) {
	t.Helper()
	a := s.Access()
	parallel(func(int) {
		_ = a.InTx(ctx, func(r access.Repo) error {
			_, _, err := r.CountEmailCodeFailure(ctx, "count@example.com", access.CodeSignin, t0, t0.Add(-time.Hour), t0.Add(-time.Hour))
			return err
		})
	})
	f, _, err := a.CountEmailCodeFailure(ctx, "count@example.com", access.CodeSignin, t0, t0.Add(-time.Hour), t0.Add(-time.Hour))
	if err != nil || f != raceCalls+1 {
		t.Fatalf("%d wrong codes counted after %d at once, %v", f, raceCalls+1, err)
	}
}

// testCodeCheckRace: wrong codes sent at once never get more than
// EmailCodeTries checks, and the right code sent at once signs in once.
func testCodeCheckRace(t *testing.T, s Store) {
	t.Helper()
	mail := &codeMail{}
	sg := access.NewSignin(access.SigninDeps{Store: s.Access(), Clock: kernel.NewFakeClock(t0), Mailer: mail,
		BaseURL: "https://cadenza.test", OwnerEmail: "owner@example.com", Local: localMode})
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
		if !kernel.Is(err, kernel.KindUnauthorized) && !kernel.Is(err, kernel.KindRateLimited) {
			t.Fatalf("wrong code %d: %v", i, err)
		}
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

// localMode is a Local-mode server, where CADENZA_OWNER_EMAIL keeps first-run
// setup by email.
func localMode() bool { return true }
