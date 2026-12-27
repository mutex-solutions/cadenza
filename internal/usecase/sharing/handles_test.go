package sharing_test

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const day = 24 * time.Hour

// joins makes an account that never chose a handle.
func (f *fixture) joins(t *testing.T, email, name string) kernel.OwnerID {
	t.Helper()
	a, err := f.Accounts.Create(ctx, account.NewAccount{Email: email, Name: name, Role: account.RoleMember})
	must(t, err)
	return a.ID
}

func (f *fixture) people(t *testing.T, who kernel.OwnerID) sharing.PeopleSettings {
	t.Helper()
	p, err := f.Sharing.People(ctx, who)
	must(t, err)
	return p
}

func (f *fixture) choose(who kernel.OwnerID, handle string) error {
	_, err := f.Sharing.SetPeople(ctx, who, sharing.PeopleInput{Handle: &handle})
	return err
}

// work is an artifact of who.
func (f *fixture) work(t *testing.T, who kernel.OwnerID) string {
	t.Helper()
	d, err := f.Library.SaveDraft(ctx, who, library.DraftInput{Title: "Work", Body: "text"})
	must(t, err)
	out, err := f.Library.PublishDraft(ctx, who, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	return out.ArtifactID
}

// with is the fixture's server again over the same storage, set up as change says.
func (f *fixture) with(change func(*sharing.Deps)) *sharing.Service {
	d := sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, Renderer: testkit.Markdown{}, Mailer: f.Mail,
		Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL, AllowLoopback: true}
	change(&d)
	return sharing.NewService(d)
}

func reasonOf(err error) (reason string, free []string) {
	if e, ok := errors.AsType[*kernel.Error](err); ok {
		return e.Reason, e.Free
	}
	return "", nil
}

func TestAHandleIsKeptForEverybody(t *testing.T) {
	f := setup(t)
	must(t, f.choose(f.chi, "mai.tran"))
	for _, c := range []struct{ email, name, want, from string }{
		{"long+work@x.vn", "", `^long$`, sharingdomain.KeptFromEmail},
		{"info@lumen.vn", "Trần Thị Mai", `^tran\.thi\.mai$`, sharingdomain.KeptFromName},
		{"info@acme.vn", "Đinh Long", `^dinh\.long$`, sharingdomain.KeptFromName},
		{"help@gmail.com", "", `^reader\.\d{4}$`, sharingdomain.KeptFromNothing},
		{"0912345678@gmail.com", "", `^reader\.\d{4}$`, sharingdomain.KeptFromNothing},
		{"mai.tran@gmail.com", "", `^mai\.tran\.[1-9]\d$`, sharingdomain.KeptFromEmail}, // taken
		{"mai_tran@gmail.com", "", `^mai\.tran\.[1-9]\d$`, sharingdomain.KeptFromEmail},
		{"rnaitran@gmail.com", "", `^rnaitran\.[1-9]\d$`, sharingdomain.KeptFromEmail}, // looks taken
		{"", "", `^reader\.\d{4}$`, sharingdomain.KeptFromNothing},
	} {
		who := f.joins(t, c.email, c.name)
		p := f.people(t, who)
		if !regexp.MustCompile(c.want).MatchString(p.Suggested) || p.SuggestedFrom != c.from || p.Handle != "" || !p.AskHandle {
			t.Errorf("%s %q: %+v, want %s from %s", c.email, c.name, p.Names, c.want, c.from)
		}
		if again := f.people(t, who); again.Suggested != p.Suggested {
			t.Errorf("%s: %s, then %s", c.email, p.Suggested, again.Suggested)
		}
	}
}

// A kept handle is nobody's yet for others, and taken for them all the same.
func TestAKeptHandleIsNotLive(t *testing.T) {
	f := setup(t)
	mai := f.joins(t, "mai.tran@x.vn", "")
	if got := f.people(t, mai).Suggested; got != "mai.tran" {
		t.Fatalf("kept %q", got)
	}
	_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@mai.tran"})
	if reason, _ := reasonOf(err); !kernel.Is(err, kernel.KindNotFound) || reason != kernel.ReasonNobody {
		t.Fatalf("a send to a kept handle: %v", err)
	}
	if found := f.find(t, f.everybody(), f.ana, "mai"); len(found) != 0 {
		t.Fatalf("offered before the person saw it: %+v", found)
	}
	if reason, _ := reasonOf(f.choose(f.bao, "mai.tran")); reason != kernel.ReasonHandleNotFree {
		t.Fatal("somebody else got a kept handle")
	}
	must(t, f.choose(mai, "@mai.tran")) // Continue
	p := f.people(t, mai)
	if p.Handle != "mai.tran" || p.Suggested != "" || p.AskHandle || p.HandleChangeAt != 0 {
		t.Fatalf("after Continue %+v", p)
	}
	f.send(t, "@mai.tran")
}

// A page left open from the sign-up, or a second tab, offers the first choice
// again: the name chosen meanwhile stays, and no change is used up.
func TestAFirstChoiceNeverReplacesALiveHandle(t *testing.T) {
	f := setup(t)
	mai := f.joins(t, "mai@x.vn", "")
	first := true
	choose := func(handle string) sharing.PeopleSettings {
		t.Helper()
		p, err := f.Sharing.SetPeople(ctx, mai, sharing.PeopleInput{Handle: &handle, HandleFirst: &first})
		must(t, err)
		return p
	}
	if p := choose("mai.vo"); p.Handle != "mai.vo" {
		t.Fatalf("the first choice: %+v", p)
	}
	if p := choose("mai"); p.Handle != "mai.vo" || p.HandleChangeAt != 0 || len(p.OldHandles) != 0 {
		t.Fatalf("the late one: %+v", p)
	}
}

func TestNotNowKeepsTheHandleAndAsksOnce(t *testing.T) {
	f := setup(t)
	mai := f.joins(t, "mai@x.vn", "")
	before := f.people(t, mai)
	seen := true
	after, err := f.Sharing.SetPeople(ctx, mai, sharing.PeopleInput{HandleSeen: &seen})
	must(t, err)
	if !before.AskHandle || after.AskHandle || after.Handle != "" || after.Suggested != before.Suggested {
		t.Fatalf("before %+v, after %+v", before.Names, after.Names)
	}
}

// Whatever the cause, the answer has the same words and the same reason, and
// names two free handles.
func TestNotFreeSaysTheSameForEveryCause(t *testing.T) {
	f := setup(t)
	svc := f.with(func(d *sharing.Deps) { d.ReservedNames = []string{"hr"} })
	mai := f.joins(t, "kept.one@x.vn", "")
	f.people(t, mai)
	must(t, f.choose(f.chi, "chi.new")) // chi is held
	who := f.joins(t, "minh@x.vn", "")
	_, err := svc.People(ctx, who)
	must(t, err)
	for _, h := range []string{"bao", "ba0", "kept.one", "kept-0ne", "chi", "admin", "adm1n", "cadenza-help", "hr"} {
		_, err := svc.SetPeople(ctx, who, sharing.PeopleInput{Handle: &h})
		e, _ := errors.AsType[*kernel.Error](err)
		if e == nil || e.Kind != kernel.KindConflict || e.Reason != kernel.ReasonHandleNotFree || e.Msg != "@"+h+" is not free here" || e.Fix != "pick another one" {
			t.Fatalf("%s: %v", h, err)
		}
		if len(e.Free) != 2 || e.Free[0] == e.Free[1] {
			t.Fatalf("%s: offers %v", h, e.Free)
		}
		for _, free := range e.Free {
			if strings.Contains(free, "adm") || strings.HasPrefix(free, "cadenza") {
				t.Errorf("%s: offers %s", h, free)
			}
		}
	}
	_, free := reasonOf(f.choose(who, "bao"))
	must(t, f.choose(who, free[0]))
}

func TestTenHandlesThatAreNotFreeInAnHour(t *testing.T) {
	f := setup(t)
	mai := f.joins(t, "mai@x.vn", "")
	for range sharingdomain.NotFreePerHour {
		wantKind(t, f.choose(mai, "bao"), kernel.KindConflict, "a taken handle")
	}
	wantKind(t, f.choose(mai, "mai.free"), kernel.KindRateLimited, "the 11th try")
	must(t, f.choose(f.chi, "chi.free")) // somebody else goes on
	f.Clock.Advance(time.Hour)
	must(t, f.choose(mai, "mai.free"))
}

// Ten sends to handles nobody has, and the next has to wait, whether the
// handle exists or not; an email still goes.
func TestTenWrongHandlesInAnHour(t *testing.T) {
	f := setup(t)
	to := func(who string) error {
		_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: who})
		return err
	}
	must(t, to("@chi")) // a right one doesn't count
	for range sharingdomain.NobodyPerHour {
		wantKind(t, to("@nobody.here"), kernel.KindNotFound, "a wrong handle")
	}
	wantKind(t, to("@nobody.here"), kernel.KindRateLimited, "the 11th wrong handle")
	wantKind(t, to("@bao"), kernel.KindRateLimited, "a right handle after ten wrong ones")
	if reason, _ := reasonOf(to("@bao")); reason != kernel.ReasonNobodyTooOften {
		t.Errorf("the reason is %q: an app can't tell that emails still go", reason)
	}
	must(t, to("new@acme.dev"))
	f.Clock.Advance(time.Hour)
	must(t, to("@bao"))
}

// What the line before the button showed goes live together with the send;
// when it isn't free, nothing goes out and nothing goes live.
func TestASendMakesWhatWasShownLive(t *testing.T) {
	f := setup(t)
	mai := f.joins(t, "mai@x.vn", "")
	art := f.work(t, mai)
	_, err := f.Sharing.Send(ctx, mai, art, sharing.SendInput{To: "@bao", As: "chi"})
	if reason, free := reasonOf(err); reason != kernel.ReasonHandleNotFree || len(free) != 2 {
		t.Fatalf("as a taken handle: %v", err)
	}
	if p := f.people(t, mai); len(f.shared(t, f.bao)) != 0 || p.Handle != "" || p.Suggested != "mai" {
		t.Fatalf("after a refused send: %+v", p.Names)
	}
	_, err = f.Sharing.Send(ctx, mai, art, sharing.SendInput{To: "@bao", As: "mai.tran"})
	must(t, err)
	if got := f.shared(t, f.bao); len(got) != 1 || got[0].From.Handle != "mai.tran" {
		t.Fatalf("bao sees %+v", got)
	}
	for _, as := range []string{"@mai.tran", ""} { // "" from an app from before
		_, err = f.Sharing.Send(ctx, mai, f.work(t, mai), sharing.SendInput{To: "@chi", As: as})
		must(t, err)
	}
}

// A kept handle the operator reserved since doesn't go live: another does.
func TestAKeptHandleReservedSinceIsReplaced(t *testing.T) {
	f := setup(t)
	mai := f.joins(t, "legal@x.vn", "")
	if got := f.people(t, mai).Suggested; got != "legal" {
		t.Fatalf("kept %q", got)
	}
	svc := f.with(func(d *sharing.Deps) { d.ReservedNames = []string{"legal"} })
	_, err := svc.Send(ctx, mai, f.work(t, mai), sharing.SendInput{To: "@bao"})
	must(t, err)
	if p := f.people(t, mai); p.Handle == "" || p.Handle == "legal" {
		t.Fatalf("live: %q", p.Handle)
	}
}

func TestAnInviteNamesAHandleThatWentLiveWithIt(t *testing.T) {
	f := setup(t)
	mai := f.joins(t, "mai@x.vn", "")
	_, err := f.Sharing.Send(ctx, mai, f.work(t, mai), sharing.SendInput{To: "new@acme.dev"})
	must(t, err)
	f.Sharing.FinishMail()
	if m := f.Mail.Last(); m.To != "new@acme.dev" || !strings.HasPrefix(m.Subject, "@mai on ") {
		t.Fatalf("mail %+v", m)
	}
}

// Accepting makes the handle live, as the card showed it or, from an app that
// shows nothing, as it was kept. Any other answer doesn't.
func TestAcceptingMakesTheHandleLive(t *testing.T) {
	f := setup(t)
	for _, c := range []struct{ email, decision, as, want string }{
		{"a1@x.vn", sharingdomain.ShareAcceptOnce, "", "a1"},
		{"a2@x.vn", sharingdomain.ShareAcceptAlways, "a2.shown", "a2.shown"},
		{"a4@x.vn", sharingdomain.ShareDecline, "a4", ""},
		{"a6@x.vn", sharingdomain.ShareBlock, "a6", ""},
	} {
		who := f.joins(t, c.email, "")
		f.sendOf(t, f.publish(t, ""), c.email)
		id := f.shared(t, who)[0].ID
		if c.want != "" {
			_, err := f.Sharing.Answer(ctx, who, id, sharing.Answer{Decision: c.decision, As: "bao"})
			if reason, _ := reasonOf(err); reason != kernel.ReasonHandleNotFree || f.shared(t, who)[0].State != sharingdomain.ShareRequest {
				t.Fatalf("%s: accepted as a taken handle: %v", c.email, err)
			}
		}
		_, err := f.Sharing.Answer(ctx, who, id, sharing.Answer{Decision: c.decision, As: c.as})
		must(t, err)
		if got := f.people(t, who).Handle; got != c.want {
			t.Errorf("%s %s: handle %q, want %q", c.email, c.decision, got, c.want)
		}
	}
}

// Allow makes the handle live with the send; Don't allow, and a public link,
// don't.
func TestAllowingASendMakesTheHandleLive(t *testing.T) {
	f := setup(t)
	must(t, f.Store.Sharing().SaveProfile(ctx, sharingdomain.DefaultProfile(f.ana)))
	kept := f.people(t, f.ana).Suggested
	ask := func(to string) string {
		out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: to})
		must(t, err)
		return out.RequestID
	}
	answer := func(id, decision, as string) error {
		_, err := f.Sharing.DecidePublish(ctx, f.ana, id, sharing.PublishAnswer{Decision: decision, Version: 1, As: as})
		return err
	}
	must(t, answer(ask("@chi"), sharingdomain.PublishDeny, "ana.x"))
	id := ask("@bao")
	if reason, _ := reasonOf(answer(id, sharingdomain.PublishAllow, "chi")); reason != kernel.ReasonHandleNotFree {
		t.Fatal("allowed as a taken handle")
	}
	if p := f.people(t, f.ana); p.Handle != "" || p.Suggested != kept || len(f.shared(t, f.bao)) != 0 {
		t.Fatalf("before the yes %+v", p.Names)
	}
	must(t, answer(id, sharingdomain.PublishAllow, "ana.shown"))
	if got := f.shared(t, f.bao); len(got) != 1 || got[0].From.Handle != "ana.shown" {
		t.Fatalf("bao sees %+v", got)
	}
}

func TestAPublicLinkMakesNoHandleLive(t *testing.T) {
	f := setup(t)
	mai := f.joins(t, "mai@x.vn", "")
	h, err := f.Sharing.PublishHere(ctx, mai)
	must(t, err)
	_, err = f.Sharing.Publish(ctx, mai, f.work(t, mai), sharing.PublishInput{HostID: h.ID})
	must(t, err)
	if p := f.people(t, mai); p.Handle != "" {
		t.Fatalf("live: %+v", p)
	}
}

// Somebody who came for a thing sent to them isn't asked on a screen: the
// card of the thing says who they will be.
func TestAnInvitedPersonIsNotAskedForAHandle(t *testing.T) {
	f := setup(t)
	f.send(t, "new@acme.dev")
	_, token, _ := strings.Cut(f.Mail.Last().Text, "/invites/")
	mai := f.joins(t, "new@acme.dev", "")
	if p := f.people(t, mai); p.AskHandle || p.Suggested != "new" {
		t.Fatalf("before they collected it: %+v", p.Names)
	}
	if other := f.people(t, f.joins(t, "other@acme.dev", "")); !other.AskHandle {
		t.Fatal("somebody else is asked")
	}
	_, err := f.Sharing.ClaimInvite(ctx, mai, strings.Fields(token)[0])
	must(t, err)
	if p := f.people(t, mai); p.AskHandle || p.Suggested != "new" {
		t.Fatalf("%+v", p.Names)
	}
}

// Everything shows the new handle, and no link changes. People who know the
// person read the old one for 90 days; strangers never do.
func TestChangingAHandle(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "@bao")
	eve, _ := f.Person(t, "eve")
	f.sendOf(t, f.publish(t, ""), "bao@example.com") // reached by email: ana doesn't learn more
	must(t, f.choose(f.bao, "bao.le"))
	changed := f.Clock.Now()
	f.Clock.Advance(10 * day)
	list, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	if c := list.Copies[0]; c.To != "@bao.le" || c.Link != sent.Link {
		t.Fatalf("ana's list %+v", c)
	}
	_, err = f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao.le"})
	wantKind(t, err, kernel.KindConflict, "a second copy under the new handle")
	wantKind(t, f.trySend("@bao"), kernel.KindNotFound, "the old handle")
	known := f.people(t, f.ana).SentTo[0]
	if known.Handle != "bao.le" || known.Was != "bao" || known.WasUntil != kernel.Millis(changed) {
		t.Fatalf("ana sees %+v", known)
	}
	if got := f.find(t, f.everybody(), eve, "bao"); len(got) != 1 || got[0].Was != "" || got[0].Known {
		t.Fatalf("a stranger sees %+v", got)
	}
	me := f.people(t, f.bao)
	if len(me.OldHandles) != 1 || me.OldHandles[0].Handle != "bao" || me.HandleChangeAt != kernel.Millis(changed.Add(30*day)) {
		t.Fatalf("bao's settings %+v", me.Names)
	}
	f.Clock.Advance(90 * day)
	if got := f.people(t, f.ana).SentTo[0]; got.Was != "" {
		t.Fatalf("after 90 days %+v", got)
	}
}

func (f *fixture) trySend(to string) error {
	_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: to})
	return err
}

func TestOneChangeInThirtyDays(t *testing.T) {
	f := setup(t)
	must(t, f.choose(f.bao, "bao.le")) // on 11 November 2026
	err := f.choose(f.bao, "bao")
	if reason, _ := reasonOf(err); reason != kernel.ReasonHandleTooSoon || kernelFix(err) != "you can change it again on 11 December 2026 UTC" {
		t.Fatalf("a second change: %v", err)
	}
	must(t, f.choose(f.bao, "bao.le")) // the same one is no change
	f.Clock.Advance(30 * day)
	must(t, f.choose(f.bao, "bao")) // takes it back
	if p := f.people(t, f.bao); p.Handle != "bao" || len(p.OldHandles) != 1 || p.OldHandles[0].Handle != "bao.le" {
		t.Fatalf("after taking it back %+v", p)
	}
	f.send(t, "@bao")
}

// An old handle is held for 90 days. Whoever gets it then is told apart, for
// a year, to people who knew the first one.
func TestAnOldHandleIsHeldThenAnotherPersons(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.chi, string(f.bao), true)) // chi knows bao
	must(t, f.choose(f.bao, "bao.le"))
	left := f.Clock.Now()
	mai := f.joins(t, "mai@x.vn", "")
	f.Clock.Advance(90*day - time.Second)
	wantKind(t, f.choose(mai, "bao"), kernel.KindConflict, "a held handle")
	f.Clock.Advance(time.Second)
	must(t, f.choose(mai, "bao"))
	art := f.work(t, mai)
	for _, to := range []string{"@chi", "@ana"} {
		_, err := f.Sharing.Send(ctx, mai, art, sharing.SendInput{To: to})
		must(t, err)
	}
	if from := f.shared(t, f.chi)[0].From; from.UsedBefore != "bao" || from.UsedBeforeUntil != kernel.Millis(left) || from.Was != "" {
		t.Fatalf("chi knew the first bao and sees %+v", from)
	}
	if from := f.shared(t, f.ana)[0].From; from.UsedBefore != "" {
		t.Fatalf("ana didn't and sees %+v", from)
	}
	f.Clock.Advance(365 * day)
	if from := f.shared(t, f.chi)[0].From; from.UsedBefore != "" {
		t.Fatalf("after a year %+v", from)
	}
	_, err := f.Sharing.Sweep(ctx)
	must(t, err)
	if old, err := f.Store.Sharing().OldHandles(ctx, f.bao); err != nil || len(old) != 0 {
		t.Fatalf("kept after everybody forgot: %+v %v", old, err)
	}
}

func (f *fixture) everybody() *sharing.Service {
	return f.with(func(d *sharing.Deps) { d.OffersEverybody = true })
}

func (f *fixture) find(t *testing.T, svc *sharing.Service, who kernel.OwnerID, q string) []sharing.FoundPerson {
	t.Helper()
	out, err := svc.FindPeople(ctx, who, q)
	must(t, err)
	return out.People
}

func handles(people []sharing.FoundPerson) (out []string) {
	for _, p := range people {
		out = append(out, p.Handle)
	}
	return out
}

func TestWhomThePeopleFieldOffers(t *testing.T) {
	f := setup(t)
	name := func(who kernel.OwnerID, name string) {
		_, err := f.Sharing.SetPeople(ctx, who, sharing.PeopleInput{Name: &name})
		must(t, err)
	}
	thu, _ := f.Person(t, "thu.le")
	name(thu, "Thu Lê")
	name(f.bao, "Bảo Lê")
	f.send(t, "@bao")
	f.sendOf(t, f.publish(t, ""), "chi@example.com") // by email: not known by handle
	for _, c := range []struct {
		q          string
		known, all []string
	}{
		{"", []string{"bao"}, []string{"bao", "chi", "thu.le"}},
		{"le", []string{"bao"}, []string{"bao", "thu.le"}}, // the known first
		{"LÊ", []string{"bao"}, []string{"bao", "thu.le"}},
		{"@thu.l", nil, []string{"thu.le"}},
		{"le thu", nil, []string{"thu.le"}},
		{"bao@example.com", nil, nil},
		{"example", nil, nil},
		{"ana", nil, nil}, // yourself
		{"%", nil, nil},
	} {
		if got := handles(f.find(t, f.Sharing, f.ana, c.q)); !slices.Equal(got, c.known) {
			t.Errorf("%q among people ana knows: %v, want %v", c.q, got, c.known)
		}
		if got := handles(f.find(t, f.everybody(), f.ana, c.q)); !slices.Equal(got, c.all) {
			t.Errorf("%q among everybody: %v, want %v", c.q, got, c.all)
		}
	}
	if got := f.find(t, f.everybody(), f.ana, "le"); !got[0].Known || got[1].Known || got[1].ID != string(thu) || got[1].Name != "Thu Lê" {
		t.Errorf("%+v", got)
	}
	must(t, f.Sharing.Block(ctx, f.ana, string(f.chi), true))
	must(t, f.Accounts.Suspend(ctx, f.ana, thu, account.SuspendInput{Suspended: true}))
	if got := handles(f.find(t, f.everybody(), f.ana, "")); !slices.Equal(got, []string{"bao"}) {
		t.Errorf("with one blocked and one suspended: %v", got)
	}
	if p := f.people(t, f.ana); p.PeopleField != sharing.OffersKnown {
		t.Errorf("the app is told %q", p.PeopleField)
	}
	if p, err := f.everybody().People(ctx, f.ana); err != nil || p.PeopleField != sharing.OffersEverybody {
		t.Errorf("the app is told %q, %v", p.PeopleField, err)
	}
}

// Somebody may have written their address as their name: the field neither
// shows it nor finds them by it.
func TestThePeopleFieldNeverSaysAnEmail(t *testing.T) {
	f := setup(t)
	name := "Chi chi@secret.example"
	_, err := f.Sharing.SetPeople(ctx, f.chi, sharing.PeopleInput{Name: &name})
	must(t, err)
	if got := f.find(t, f.everybody(), f.ana, "chi"); len(got) != 1 || got[0].Name != "" {
		t.Errorf("found %+v", got)
	}
	if got := f.find(t, f.everybody(), f.ana, "secret"); len(got) != 0 {
		t.Errorf("found by address: %+v", got)
	}
}

func TestThePeopleFieldOffersTwentyAtMost(t *testing.T) {
	f := setup(t)
	for i := range 25 {
		who := kernel.OwnerID("o_many_" + string(rune('a'+i)))
		must(t, f.Store.Sharing().SaveProfile(ctx, sharingdomain.Profile{Owner: who, Handle: "many." + string(rune('a'+i)), WhoCanSend: sharingdomain.SendersApprove}))
	}
	if got := f.find(t, f.everybody(), f.ana, "many"); len(got) != 20 {
		t.Fatalf("%d offered", len(got))
	}
}
