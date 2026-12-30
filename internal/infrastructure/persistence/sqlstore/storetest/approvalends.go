package storetest

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// approverEnds are the ways an approver's sign-in ends: those of signOuts, and
// the ways specific to approvals.
func approverEnds() []signOut {
	return append(signOuts(),
		signOut{"Local browser signs in again", func(p signedInPeople) string { return p.session }, func(w *keyWorld, p signedInPeople) error {
			_, err := w.signin().Open(w.ctx, access.Client{OldToken: p.token}, owner, access.MethodEmail)
			return err
		}},
		signOut{"passkeys removed on the server", func(p signedInPeople) string { return p.browser }, func(w *keyWorld, _ signedInPeople) error {
			_, err := w.signin().RemoveOwnerPasskeys(w.ctx)
			return err
		}},
		signOut{"app token used twice", func(p signedInPeople) string { return p.app }, func(w *keyWorld, p signedInPeople) error {
			a, used := w.store.Access(), "cz_rt_"+p.app
			must(w.T, a.CreateRefreshToken(w.ctx, &access.RefreshToken{TokenHash: kernel.HashSecret(used), DeviceID: p.app, Account: owner,
				CreatedAt: w.clock.Now(), ExpiresAt: w.clock.Now().Add(time.Hour)}))
			if _, err := a.UseRefreshToken(w.ctx, kernel.HashSecret(used), w.clock.Now()); err != nil {
				return err
			}
			_, err := w.signin().AppToken(w.ctx, access.Client{}, access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: used})
			if !kernel.Is(err, kernel.KindUnauthorized) {
				w.Errorf("a token used twice: %v", err)
			}
			return nil
		}})
}

// endsAll are the ways that end every approval of the account, whoever made it.
var endsAll = []string{"everywhere else", "Local reset", "account suspended", "account suspended, Local"}

// leavesApproved are the ways a person signs their own device out: what it
// approved, and what collected its sign-in, stays.
var leavesApproved = []string{"signed out", "signed in again in the same browser", "parent signed out", "Local session deleted", "Local browser signs in again",
	"passkeys removed on the server", "app token used twice"}

// approvals is the approving side of a server in one mode.
type approvals struct {
	*keyWorld
	*access.Service
}

// eachApprover runs test for every way an approver's sign-in ends, in each
// mode where that sign-in may approve a device.
func eachApprover(t *testing.T, s Store, test func(w approvals, way signOut)) {
	w := newKeyWorld(t, s.(KeyStore))
	w.withAccount()
	must(t, s.Access().UpdateOwnerPassword(ctx, owner, "fixture"))
	for _, way := range approverEnds() {
		for mode, local := range map[string]bool{"Local": true, "Public": false} {
			if !local && strings.HasPrefix(way.who(signedInPeople{session: accessdomain.ParentWebSession}), accessdomain.ParentWebSession) {
				continue // a Local device approves nobody in Public mode
			}
			t.Run(way.name+"/"+mode, func(t *testing.T) {
				one := *w
				one.T = t
				svc := one.access()
				svc.UseLocalMode(func() bool { return local })
				defer func() { w.created = one.created }()
				test(approvals{&one, svc}, way)
			})
		}
	}
}

// approver is the person on the sign-in ref names.
func (w approvals) approver(p signedInPeople, ref string) *accessdomain.Principal {
	who := &accessdomain.Principal{Owner: owner, Role: accessdomain.RoleOwner, DeviceID: ref}
	if hash, ok := strings.CutPrefix(ref, accessdomain.ParentWebSession); ok {
		who.DeviceID, who.WebSession, who.WebDevice = "", hash, p.device
	}
	return who
}

func (w approvals) asks() access.DeviceRequestOutput {
	w.Helper()
	req, err := w.RequestDevice(w.ctx, access.DeviceAsk{Name: "Tablet"})
	must(w.T, err)
	return req
}

func (w approvals) stored(req access.DeviceRequestOutput) string {
	w.Helper()
	d, err := w.store.Access().GetDeviceRequest(w.ctx, req.RequestID)
	must(w.T, err)
	return d.Status
}

// An approval that nobody collected ends with the sign-in it was made from,
// whichever way that ends. Another device's approval stays, unless everything
// ends.
func testApprovalEndsWithApprover(t *testing.T, s Store) {
	eachApprover(t, s, func(w approvals, way signOut) {
		p := w.signIns()
		mine, theirs, late := w.asks(), w.asks(), w.asks()
		_, err := w.ApproveDevice(w.ctx, w.approver(p, way.who(p)), mine.Code)
		must(w.T, err)
		_, err = w.ApproveDevice(w.ctx, w.approver(p, p.other), theirs.Code)
		must(w.T, err)
		must(w.T, way.end(w.keyWorld, p))
		if got := w.stored(mine); got != access.DeviceRequestCancelled {
			w.Errorf("the approval is %s, want cancelled", got)
		}
		for range 2 {
			if poll, err := w.PollDevice(w.ctx, mine.RequestID, mine.Secret); err != nil || poll.Out.Status != access.DeviceDenied || poll.Out.Token != "" {
				w.Errorf("collecting it: %q, a sign-in %t, %v", poll.Out.Status, poll.Out.Token != "", err)
			}
		}
		want := access.DeviceApproved
		if slices.Contains(endsAll, way.name) || way.name == "passkeys removed on the server" {
			want = access.DeviceDenied
		}
		if poll, err := w.PollDevice(w.ctx, theirs.RequestID, theirs.Secret); err != nil || poll.Out.Status != want {
			w.Errorf("collecting another device's approval: %q, %v, want %q", poll.Out.Status, err, want)
		}
		if _, err := w.ApproveDevice(w.ctx, w.approver(p, way.who(p)), late.Code); !kernel.Is(err, kernel.KindUnauthorized) {
			w.Errorf("approving one afterwards: %v", err)
		}
	})
}

// Approving, collecting and the end of the approver's sign-in at once: the
// device collected before the end, or it never does.
func testApprovalEndRace(t *testing.T, s Store) {
	eachApprover(t, s, func(w approvals, way signOut) {
		collected := 0
		for range 10 {
			p, req := w.signIns(), w.asks()
			who := w.approver(p, way.who(p))
			if w.created%2 == 0 { // the end meets the collecting more often when the approval is there
				_, err := w.ApproveDevice(w.ctx, who, req.Code)
				must(w.T, err)
			}
			start := make(chan struct{})
			over := make(chan struct{})
			var ended, asked error
			var poll access.DevicePoll
			var all sync.WaitGroup
			all.Go(func() {
				<-start
				_, err := w.ApproveDevice(w.ctx, who, req.Code)
				if err != nil && !kernel.Is(err, kernel.KindUnauthorized) && !kernel.Is(err, kernel.KindNotFound) && !kernel.Is(err, kernel.KindConflict) {
					w.Errorf("approving: %v", err)
				}
			})
			all.Go(func() {
				<-start
				poll, asked = w.PollDevice(w.ctx, req.RequestID, req.Secret)
			})
			all.Go(func() { <-start; ended = way.end(w.keyWorld, p); close(over) })
			all.Go(func() {
				<-over
				if late, err := w.PollDevice(w.ctx, req.RequestID, req.Secret); err == nil && late.Out.Token != "" {
					w.Error("collected after the approver signed out")
				}
			})
			close(start)
			all.Wait()
			must(w.T, ended)
			must(w.T, asked)
			w.settled(way, req, poll, &collected)
		}
		w.Logf("%d of 10 collected before the end", collected)
	})
}

// settled checks one round of the race once everything in it is over.
func (w approvals) settled(way signOut, req access.DeviceRequestOutput, poll access.DevicePoll, collected *int) {
	w.Helper()
	if poll.Out.Token == "" {
		if got := w.stored(req); got == access.DeviceRequestApproved {
			w.Error("an approval is left after its approver signed out")
		}
		if late, err := w.PollDevice(w.ctx, req.RequestID, req.Secret); err != nil || late.Out.Token != "" {
			w.Errorf("collected after the approver signed out: a sign-in %t, %v", late.Out.Token != "", err)
		}
		return
	}
	*collected++
	_, err := w.Authenticate(w.ctx, poll.Out.Token)
	if stays := slices.Contains(leavesApproved, way.name); stays != (err == nil) && way.name != "passkeys removed on the server" {
		w.Errorf("the device that collected first stays signed in: %v, want it to stay: %t", err, stays)
	}
}
