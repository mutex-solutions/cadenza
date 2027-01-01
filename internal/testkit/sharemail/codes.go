package sharemail

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

var sixDigits = regexp.MustCompile(`\b\d{6}\b`)

// signInByEmail stores whether people may sign in by email.
func (w *world) signInByEmail(t *testing.T, on string) {
	t.Helper()
	must(t, w.store.Access().SaveSigninSettings(t.Context(), []byte(`{"passkey":true,"email_link":`+on+`}`), time.Now()))
}

// asks is somebody asking for a sign-in code in their one browser.
func (w *world) asks(t *testing.T, email string) (access.Client, string) {
	t.Helper()
	c := access.Client{Binding: "browser of " + email, IP: "203.0.113.9"}
	sent, err := w.signin.EmailLink(t.Context(), c, email, "")
	must(t, err)
	return c, sent.Attempt
}

// invited is an invite of the owner's: its id and token.
func (w *world) invited(t *testing.T, email string) (id, token string) {
	t.Helper()
	out, err := w.accounts.Invite(t.Context(), w.root, account.InviteInput{Email: email})
	must(t, err)
	_, token, _ = strings.Cut(out.Link, account.InvitePath)
	return out.ID, token
}

// Codes checks the emails with sign-in codes and links the same way.
func Codes(t *testing.T, open func(*testing.T) storetest.Store) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t, open(t))
		run, end := context.WithCancel(t.Context())
		done := make(chan struct{})
		givenUp := 0
		go func() {
			defer close(done)
			w.signin.RunMail(run, func(error) { givenUp++ })
		}()
		synctest.Wait()
		w.codesAfter(t)
		w.inviteLinksAfter(t)
		w.signinDB.hangs.Store(true)
		for range 3 {
			x := w.scene(t)
			w.asks(t, x.baoMail())
		}
		synctest.Wait()
		stop := time.Now()
		end()
		<-done
		if took := time.Since(stop); took > 2*account.MailAsks {
			t.Errorf("a database that hangs held up the stop for %v", took)
		}
		if givenUp > 1 {
			t.Errorf("%d codes were given up, want at most the one whose time was up", givenUp)
		}
		w.sharing.FinishMail()
	})
}

// codeMail asks while the mail server is away for the first try and back for
// the second, with happen in between; want emails must go out.
func (w *world) codeMail(t *testing.T, what string, want int, ask, happen func(x *scene)) {
	t.Helper()
	x := w.scene(t)
	w.mail.away.Store(true)
	before, tries := len(w.mail.took()), w.mail.tries.Load()
	ask(x)
	synctest.Wait()
	if w.mail.tries.Load() == tries && !w.signinDB.away.Load() {
		t.Errorf("%s: not tried at once", what)
	}
	happen(x)
	w.mail.away.Store(false)
	w.signinDB.away.Store(false)
	time.Sleep(20 * time.Minute)
	synctest.Wait()
	if got := len(w.mail.took()) - before; got != want {
		t.Errorf("%s: %d emails, want %d", what, got, want)
	}
}

func nothing(*scene) {}

func (w *world) switchOff(t *testing.T) func(*scene) {
	return func(*scene) { w.signInByEmail(t, "false") }
}

func (w *world) codesAfter(t *testing.T) {
	t.Helper()
	var c access.Client
	var attempt string
	asks := func(x *scene) { c, attempt = w.asks(t, x.baoMail()) }
	w.codeMail(t, "a code, nothing happened", 1, asks, nothing)
	w.codeMail(t, "a code, a newer one was asked for", 1, asks, asks)
	w.codeMail(t, "a code that was used", 0, asks, func(*scene) {
		_, err := w.signin.EmailCodeSignin(t.Context(), c, attempt, sixDigits.FindString(w.mail.lastText()))
		must(t, err)
	})
	w.codeMail(t, "a code whose time is up", 0, asks, func(*scene) { time.Sleep(access.EmailLinkTTL) })
	w.codeMail(t, "a code, the person was suspended", 0, asks, func(x *scene) { x.suspends(t, x.bao, true) })
	w.codeMail(t, "a code, the account was deleted", 0, asks, func(x *scene) { x.deletes(t, x.bao) })
	w.codeMail(t, "a code, the address moved", 0, asks, func(x *scene) {
		must(t, w.store.Access().SetPendingAccountEmail(t.Context(), x.bao, "moved-"+x.baoMail()))
		_, err := w.store.Access().VerifyAccountEmail(t.Context(), x.bao, "moved-"+x.baoMail())
		must(t, err)
	})
	w.codeMail(t, "a code, sign-in by email was switched off", 0, asks, w.switchOff(t))
	w.signInByEmail(t, "true")
	signsUp := func(x *scene) { w.asks(t, x.fresh) }
	w.codeMail(t, "a code to sign up, nothing happened", 1, signsUp, nothing)
	w.codeMail(t, "a code to sign up, sign-in by email was switched off", 0, signsUp, w.switchOff(t))
	w.signInByEmail(t, "true")
	w.codeMail(t, "a code, the database is away", 1, func(x *scene) {
		w.signinDB.away.Store(true)
		w.mail.away.Store(false)
		tries := w.mail.tries.Load()
		asks(x)
		time.Sleep(15 * time.Second)
		if w.mail.tries.Load() != tries {
			t.Error("a code went out unasked")
		}
	}, nothing)
}

func (w *world) inviteLinksAfter(t *testing.T) {
	t.Helper()
	var invite, token string
	invites := func(x *scene) {
		invite, token = w.invited(t, x.fresh)
		must(t, w.signin.InviteEmailLink(t.Context(), access.Client{Binding: "browser", IP: "203.0.113.9"}, token))
	}
	w.codeMail(t, "an invite's link, nothing happened", 1, invites, nothing)
	w.codeMail(t, "an invite's link, the invite was revoked", 0, invites, func(*scene) { must(t, w.accounts.RevokeInvite(t.Context(), w.root, invite)) })
	w.codeMail(t, "an invite's link, the invite was used", 0, invites, func(x *scene) {
		_, err := w.accounts.AcceptInvite(t.Context(), token, x.fresh, "")
		must(t, err)
	})
	w.codeMail(t, "an invite's link, sign-in by email was switched off", 0, invites, w.switchOff(t))
	w.signInByEmail(t, "true")
}
