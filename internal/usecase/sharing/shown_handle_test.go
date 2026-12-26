package sharing_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// changed fails unless err says that the app showed an old handle and names
// the one the person has now.
func changed(t *testing.T, err error, now string) {
	t.Helper()
	e, _ := errors.AsType[*kernel.Error](err)
	if e == nil || e.Kind != kernel.KindConflict || e.Reason != kernel.ReasonHandleChanged || !slices.Equal(e.Free, []string{now}) {
		t.Fatalf("%+v, want a changed handle, now @%s", err, now)
	}
}

// The app is open while the handle changes in another tab, or an admin takes
// it away. A press on Send, Accept or Allow then does nothing: the app has to
// show the handle of now first. What it shows next works.
func TestNothingGoesOutUnderAHandleNotShown(t *testing.T) {
	for _, taken := range []bool{false, true} {
		t.Run(fmt.Sprintf("taken %v", taken), func(t *testing.T) {
			f := setup(t)
			f.sendOf(t, f.publish(t, ""), "@bao")
			got := f.shared(t, f.bao)[0].ID
			_, err := f.Sharing.Send(ctx, f.bao, f.work(t, f.bao), sharing.SendInput{To: "@ana", As: "bao"})
			must(t, err)
			waiting := f.shared(t, f.ana)[0].ID
			asked, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@chi"})
			must(t, err)

			now := map[kernel.OwnerID]string{}
			for who, old := range map[kernel.OwnerID]string{f.ana: "ana", f.bao: "bao"} {
				if taken {
					must(t, f.Store.Account().InTx(ctx, func(r account.Repo) error {
						_, err := r.TakeHandle(ctx, who, old, f.Clock.Now())
						return err
					}))
					now[who] = f.people(t, who).Suggested
				} else {
					now[who] = old + ".new"
					must(t, f.choose(who, now[who]))
				}
			}
			send := func(as string) error {
				_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "new@acme.dev", As: as})
				return err
			}
			accept := func(as string) error {
				_, err := f.Sharing.Answer(ctx, f.bao, got, sharing.Answer{Decision: sharingdomain.ShareAcceptOnce, As: as})
				return err
			}
			allow := func(as string) error {
				_, err := f.Sharing.DecidePublish(ctx, f.ana, asked.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1, As: as})
				return err
			}
			mails := len(f.Mail.Sent)
			changed(t, send("ana"), now[f.ana])
			changed(t, accept("bao"), now[f.bao])
			changed(t, allow("ana"), now[f.ana])
			rcs, err := f.Store.Sharing().ListRecipients(ctx, got)
			must(t, err)
			if len(f.Mail.Sent) != mails || len(f.shared(t, f.chi)) != 0 || rcs[0].State != sharingdomain.ShareRequest {
				t.Fatal("something went out")
			}
			for who, handle := range now {
				if p := f.people(t, who); (p.Handle == handle) == taken {
					t.Fatalf("after the refusals %+v", p)
				}
			}
			must(t, send(now[f.ana]))
			must(t, accept(now[f.bao]))
			must(t, allow(now[f.ana]))
			if from := f.shared(t, f.chi)[0].From; from.Handle != now[f.ana] || f.shared(t, f.ana)[0].ID != waiting {
				t.Fatalf("chi sees %+v", from)
			}
		})
	}
}

// The same through another source, from a server in Local mode.
func TestNothingGoesThroughASourceUnderAHandleNotShown(t *testing.T) {
	f := setup(t)
	home, me, art, host, _ := atHome(t, f)
	send := func(to, as string) error {
		_, err := home.Send(ctx, me, art, sharing.SendInput{To: to, HostID: host.ID, As: as})
		return err
	}
	must(t, send("@chi", "mai"))
	from := kernel.OwnerID(f.shared(t, f.chi)[0].From.ID)
	must(t, f.choose(from, "mai.new"))
	changed(t, send("@bao", "mai"), "mai.new")
	must(t, f.Store.Account().InTx(ctx, func(r account.Repo) error {
		_, err := r.TakeHandle(ctx, from, "mai.new", f.Clock.Now())
		return err
	}))
	there, err := home.HostHandle(ctx, me, host.ID)
	must(t, err)
	changed(t, send("@bao", "mai.new"), there.Suggested)
	if len(f.shared(t, f.bao)) != 0 {
		t.Fatal("bao got it")
	}
	must(t, send("@bao", there.Suggested))
	if got := f.shared(t, f.bao); len(got) != 1 || got[0].From.Handle != there.Suggested {
		t.Fatalf("bao sees %+v", got)
	}
}

// Whether a handle is kept, held, taken away, left by a deleted account or
// was never anybody's, a send, a send through a source and an agent get the
// same answer.
func TestAWrongHandleTellsNothing(t *testing.T) {
	f := setup(t)
	f.people(t, f.joins(t, "is.kept@x.vn", ""))
	must(t, f.choose(f.bao, "bao.new")) // @bao is held
	dan, _ := f.Person(t, "dan")
	must(t, f.Accounts.DeleteMember(ctx, f.ana, dan, "dan@example.com"))
	must(t, f.Store.Account().InTx(ctx, func(r account.Repo) error {
		_, err := r.TakeHandle(ctx, f.chi, "chi", f.Clock.Now())
		return err
	}))
	home, me, art, host, _ := atHome(t, f)
	for _, h := range []string{"never.was", "is.kept", "bao", "dan", "chi"} {
		want := "nobody is @" + h + " on cadenza.test"
		_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@" + h})
		e, _ := errors.AsType[*kernel.Error](err)
		if e == nil || e.Kind != kernel.KindNotFound || e.Reason != kernel.ReasonNobody || e.Msg != want || e.Fix != "check the handle, or send to their email" || e.Free != nil {
			t.Errorf("a send to %s: %+v", h, err)
		}
		_, err = home.Send(ctx, me, art, sharing.SendInput{To: "@" + h, HostID: host.ID})
		if e, _ = errors.AsType[*kernel.Error](err); e == nil || e.Reason != kernel.ReasonNobody || e.Msg != want {
			t.Errorf("through a source to %s: %+v", h, err)
		}
	}
}

// An agent that asks to send hears the same of every handle, live or not:
// only the owner's Allow finds out.
func TestAnAgentLearnsNoHandle(t *testing.T) {
	f := setup(t)
	f.people(t, f.joins(t, "is.kept@x.vn", ""))
	var first sharing.AgentShareOutput
	for i, h := range []string{"@bao", "@never.was", "@is.kept"} {
		out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: h})
		must(t, err)
		if out.RequestID == "" {
			t.Fatalf("%s: %+v", h, out)
		}
		out.RequestID = ""
		if i == 0 {
			first = out
		} else if fmt.Sprintf("%+v", out) != fmt.Sprintf("%+v", first) {
			t.Errorf("%s: %+v, the first %+v", h, out, first)
		}
	}
}

// looks is a store that notes which looks at one handle were taken.
type looks struct {
	sharing.Store
	at   string
	seen *[]string
}

func (l looks) InTx(c context.Context, fn func(sharing.Repo) error) error {
	return l.Store.InTx(c, func(r sharing.Repo) error { return fn(looksRepo{r, l}) })
}

type looksRepo struct {
	sharing.Repo
	l looks
}

func (r looksRepo) HandleInUse(c context.Context, h string, but kernel.OwnerID) (bool, error) {
	if h == r.l.at {
		*r.l.seen = append(*r.l.seen, "in use")
	}
	return r.Repo.HandleInUse(c, h, but)
}

func (r looksRepo) OldHandlesLike(c context.Context, h string) ([]sharingdomain.OldHandle, error) {
	if h == r.l.at {
		*r.l.seen = append(*r.l.seen, "held")
	}
	return r.Repo.OldHandlesLike(c, h)
}

// The server does the same work for every cause a handle isn't free, so the
// time an answer takes doesn't tell the cause.
func TestNotFreeTakesTheSameWorkForEveryCause(t *testing.T) {
	f := setup(t)
	must(t, f.choose(f.chi, "chi.new")) // @chi is held
	who := f.joins(t, "minh@x.vn", "")
	f.people(t, who)
	for _, h := range []string{"bao", "chi", "admin"} {
		var seen []string
		svc := f.with(func(d *sharing.Deps) { d.Store = looks{d.Store, h, &seen} })
		if _, err := svc.SetPeople(ctx, who, sharing.PeopleInput{Handle: &h}); !kernel.HasReason(err, kernel.ReasonHandleNotFree) {
			t.Fatalf("%s: %v", h, err)
		}
		if !slices.Equal(seen, []string{"in use", "held"}) {
			t.Errorf("%s: looked for %v", h, seen)
		}
	}
}
