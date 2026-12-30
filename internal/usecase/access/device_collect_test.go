package access_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// connectsAs connects the phone or browser that keeps install, approved by p.
func connectsAs(t *testing.T, e *testkit.Env, p *accessdomain.Principal, install access.DeviceAsk) string {
	t.Helper()
	req, err := e.Access.RequestDevice(ctx, install)
	must(t, err)
	dev, err := e.Access.ApproveDevice(ctx, p, req.Code)
	must(t, err)
	return claimOnce(t, e, req, dev.ID)
}

func asDevice(t *testing.T, e *testkit.Env, token string) *accessdomain.Principal {
	t.Helper()
	p, err := e.Access.Authenticate(ctx, token)
	must(t, err)
	return p
}

// A phone that connects again takes the place of its earlier sign-in, also
// when that is the one that approved it. What the earlier one approved for
// somebody else, and nobody collected, ends with it.
func TestConnectingAgainEndsWhatTheOldSignInApproved(t *testing.T) {
	e, owner, _ := localEnv(t)
	phone := asDevice(t, e, connectsAs(t, e, asOwner(owner), install("Fold", installA)))
	waiting, err := e.Access.RequestDevice(ctx, install("Tablet", installB))
	must(t, err)
	_, err = e.Access.ApproveDevice(ctx, phone, waiting.Code)
	must(t, err)

	again := connectsAs(t, e, phone, install("Fold", installA))
	asDevice(t, e, again)
	if poll, err := e.Access.PollDevice(ctx, waiting.RequestID, waiting.Secret); err != nil || poll.Out.Status != access.DeviceDenied || poll.Out.Token != "" {
		t.Errorf("the tablet: %q, a sign-in %t, %v", poll.Out.Status, poll.Out.Token != "", err)
	}
	if list, err := e.Access.Devices(ctx, asOwner(owner)); err != nil || len(list.Devices) != 1 {
		t.Errorf("listed: %+v, %v", list, err)
	}
}

// What the server console approved waits for the device, whoever signs out.
func TestAConsoleApprovalWaitsForItsDevice(t *testing.T) {
	e, owner, _ := localEnv(t)
	sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Local: func() bool { return true }})
	browser := connectsAs(t, e, asOwner(owner), install("Browser", installB))
	req, err := e.Access.RequestDevice(ctx, install("Fold", installA))
	must(t, err)
	dev, err := e.Access.ApproveDevice(ctx, asOwner(owner), req.Code)
	must(t, err)
	must(t, sg.Signout(ctx, browser))
	asDevice(t, e, claimOnce(t, e, req, dev.ID))
}

// An approver whose year is over approves nobody any more.
func TestAnApprovalEndsWhenItsApproverRunsOut(t *testing.T) {
	e, owner, _ := localEnv(t)
	browser := asDevice(t, e, connectsAs(t, e, asOwner(owner), install("Browser", installB)))
	e.Clock.Advance(access.DeviceSessionTTL - access.DeviceRequestTTL/2)
	req, err := e.Access.RequestDevice(ctx, install("Fold", installA))
	must(t, err)
	_, err = e.Access.ApproveDevice(ctx, browser, req.Code)
	must(t, err)
	e.Clock.Advance(access.DeviceRequestTTL / 2)
	if poll, err := e.Access.PollDevice(ctx, req.RequestID, req.Secret); err != nil || poll.Out.Status != access.DeviceDenied {
		t.Errorf("collected from an approver that ran out: %q, %v", poll.Out.Status, err)
	}
	_, err = e.Access.ApproveDevice(ctx, browser, req.Code)
	wantKind(t, err, kernel.KindUnauthorized)
}

// The request can expire while the poll waits for the account lock.
func TestCollectionChecksTimeAfterTakingAccountLock(t *testing.T) {
	e, owner, _ := localEnv(t)
	req, err := e.Access.RequestDevice(ctx, ask("Tablet"))
	must(t, err)
	_, err = e.Access.ApproveDevice(ctx, asOwner(owner), req.Code)
	must(t, err)
	s := access.NewService(waitToCollect{e.Store.Access(), e.Clock}, e.Clock, e.Bus)
	s.EnableLocalMode(access.NewConsoleKey())
	poll, err := s.PollDevice(ctx, req.RequestID, req.Secret)
	must(t, err)
	if poll.Out.Status != access.DeviceExpired {
		t.Errorf("after the wait: %q", poll.Out.Status)
	}
}

type waitToCollect struct {
	access.Store
	clock *kernel.FakeClock
}

func (s waitToCollect) InTx(ctx context.Context, fn func(access.Repo) error) error {
	return s.Store.InTx(ctx, func(r access.Repo) error { return fn(waitForOwner{r, s.clock}) })
}

type waitForOwner struct {
	access.Repo
	clock *kernel.FakeClock
}

func (r waitForOwner) LockOwner(ctx context.Context, owner kernel.OwnerID) error {
	r.clock.Advance(access.DeviceRequestTTL + 1)
	return r.Repo.LockOwner(ctx, owner)
}
