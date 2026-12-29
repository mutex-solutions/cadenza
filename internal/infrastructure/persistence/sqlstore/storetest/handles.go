package storetest

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func handleTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"HandleProfile":      testHandleProfile,
		"OldHandles":         testOldHandles,
		"KnownPeople":        testKnownPeople,
		"FindPeople":         testFindPeople,
		"TakeHandle":         testTakeHandle,
		"HeldAfterDeletion":  testHeldAfterDeletion,
		"Blockers":           testBlockers,
		"LibrarySenderKnown": testLibrarySenderKnown,
		"WriterKnown":        testWriterKnown,
		"HandleMadeOnceRace": testHandleMadeOnceRace,
		"HandleClaimRace":    testHandleClaimRace,
	}
}

func handled(who kernel.OwnerID, handle string) sharingdomain.Profile {
	return sharingdomain.Profile{Owner: who, Handle: handle, WhoCanSend: sharingdomain.SendersApprove}
}

func inUse(t *testing.T, s Store, handle string, except kernel.OwnerID) bool {
	t.Helper()
	used, err := s.Sharing().HandleInUse(ctx, handle, except)
	must(t, err)
	return used
}

// What a profile says of its handle round-trips; a live and a kept handle are
// in use, with everything that looks like them, for everybody else.
func testHandleProfile(t *testing.T, s Store) {
	st := s.Sharing()
	kept := handled("mai", "")
	kept.Kept, kept.KeptFrom, kept.Asked, kept.Taken = "mai.tran", sharingdomain.KeptFromEmail, true, "admin.mai"
	must(t, st.SaveProfile(ctx, kept))
	live := handled("bao", "bao1")
	live.ChangedAt = at
	must(t, st.SaveProfile(ctx, live))
	for _, want := range []sharingdomain.Profile{kept, live} {
		got, err := st.GetProfile(ctx, want.Owner)
		must(t, err)
		if got.Handle != want.Handle || got.Kept != want.Kept || got.KeptFrom != want.KeptFrom || got.Asked != want.Asked ||
			got.Taken != want.Taken || !got.ChangedAt.Equal(want.ChangedAt) {
			t.Fatalf("%+v, want %+v", got, want)
		}
	}
	for h, want := range map[string]bool{"mai.tran": true, "rnai-tran": true, "ma1tran": true, "bao1": true, "baol": true, "bao": false} {
		if got := inUse(t, s, h, "chi"); got != want {
			t.Errorf("%s in use: %v", h, got)
		}
	}
	if inUse(t, s, "mai.tran", "mai") {
		t.Error("a handle is in use for its owner")
	}
	all, err := st.FindPeople(ctx, "chi", nil, "", 10)
	must(t, err)
	if len(all) != 1 || all[0].Owner != "bao" {
		t.Fatalf("live handles %+v", all)
	}
}

func oldNames(t *testing.T, s Store, like string) (out []string) {
	t.Helper()
	old, err := s.Sharing().OldHandlesLike(ctx, like)
	must(t, err)
	for _, o := range old {
		out = append(out, o.Handle)
	}
	return out
}

// An old handle is found by itself and its look-alikes, and forgotten once
// nobody is held off or told any more.
func testOldHandles(t *testing.T, s Store) {
	st := s.Sharing()
	must(t, st.AddOldHandle(ctx, sharingdomain.NewOldHandle("mai", "mai", sharingdomain.HandleChanged, at)))
	must(t, st.AddOldHandle(ctx, sharingdomain.NewOldHandle("mai", "mai.two", sharingdomain.HandleChanged, at.Add(time.Hour))))
	must(t, st.AddOldHandle(ctx, sharingdomain.NewOldHandle("bao", "bao", sharingdomain.HandleTaken, at)))
	if got := oldNames(t, s, "ma1"); !slices.Equal(got, []string{"mai"}) {
		t.Fatalf("like ma1: %v", got)
	}
	mine, err := st.OldHandles(ctx, "mai")
	must(t, err)
	if len(mine) != 2 || mine[0].Handle != "mai.two" || !mine[1].EndedAt.Equal(at) || !mine[1].Until.Equal(at.Add(sharingdomain.HandleHeldFor)) {
		t.Fatalf("mai's %+v", mine)
	}
	must(t, st.DropOldHandle(ctx, "bao", "mai")) // not bao's
	must(t, st.DropOldHandle(ctx, "mai", "mai.two"))
	must(t, st.PurgeOldHandles(ctx, at.Add(sharingdomain.UsedBeforeFor-time.Hour)))
	if got := oldNames(t, s, "mai"); len(got) != 1 {
		t.Fatalf("within a year %v", got)
	}
	must(t, st.PurgeOldHandles(ctx, at.Add(2*sharingdomain.UsedBeforeFor)))
	if len(oldNames(t, s, "mai"))+len(oldNames(t, s, "mai.two")) != 0 || len(oldNames(t, s, "bao")) != 1 {
		t.Fatal("after two years only the handle taken away stays")
	}
}

// Whom somebody dealt with, by handle: contacts, people sent to, people
// something was accepted from. Not one only reached by email, nor whose
// thing still waits or was declined.
func testKnownPeople(t *testing.T, s Store) {
	st := s.Sharing()
	for _, who := range []string{"bao", "chi", "dung", "eve", "giang", "hoa", "khoa", "lan"} {
		must(t, st.SaveProfile(ctx, handled(kernel.OwnerID(who), who)))
		must(t, st.AddOldHandle(ctx, sharingdomain.NewOldHandle(kernel.OwnerID(who), who+".old", sharingdomain.HandleChanged, at)))
	}
	must(t, st.AddOldHandle(ctx, sharingdomain.NewOldHandle("bao", "bao.taken", sharingdomain.HandleTaken, at)))
	must(t, st.AddContact(ctx, "ana", "bao", at))
	for to, who := range map[string]kernel.OwnerID{"@chi": "chi", "eve@example.com": "eve"} {
		must(t, st.CreateSent(ctx, &sharingdomain.Sent{ID: kernel.NewID("sc"), Owner: "ana", ArtifactID: "t_1", Audience: sharingdomain.AudiencePerson, To: to, Recipient: who, CreatedAt: at, UpdatedAt: at}))
	}
	for who, state := range map[kernel.OwnerID]string{"dung": sharingdomain.ShareAccepted, "giang": sharingdomain.ShareRequest, "hoa": sharingdomain.ShareDeclined} {
		c, err := sharing.NewCopy(who, sharingdomain.AudiencePerson, sharing.CopyContent{Title: "Plan", Kind: "post", Version: 1},
			sharing.CopyOrigin{ArtifactID: "t_1", Version: 1}, at)
		must(t, err)
		must(t, st.CreateCopy(ctx, c))
		rc := sharingdomain.NewRecipient(c.ID, "ana", sharingdomain.AsRequest, false, at)
		must(t, st.CreateRecipient(ctx, rc))
		rc.State = state
		must(t, st.UpdateRecipient(ctx, rc))
	}
	// Khoa and Lan told ana about a public page; she accepted Khoa's.
	for who, state := range map[kernel.OwnerID]string{"khoa": sharingdomain.ShareAccepted, "lan": sharingdomain.ShareRequest} {
		rc := sharingdomain.NewRecipient("c_"+string(who), "ana", sharingdomain.AsRequest, false, at)
		rc.Page, rc.State = true, state
		must(t, st.SavePageReader(ctx, who, rc))
	}
	people, err := st.KnownPeople(ctx, "ana")
	must(t, err)
	var got []string
	for i := range people {
		got = append(got, people[i].Handle)
	}
	if want := []string{"bao", "chi", "dung", "khoa"}; !slices.Equal(got, want) {
		t.Fatalf("ana knows %v, want %v", got, want)
	}
	old, err := st.KnownOldHandles(ctx, "ana")
	must(t, err)
	got = nil
	for _, o := range old {
		got = append(got, o.Handle+" "+o.Name)
	}
	slices.Sort(got)
	if want := []string{"bao.old @bao", "chi.old @chi", "dung.old @dung", "khoa.old @khoa"}; !slices.Equal(got, want) {
		t.Fatalf("their old handles %v, want %v", got, want)
	}
	if people, err = st.KnownPeople(ctx, "bao"); err != nil || len(people) != 0 {
		t.Fatalf("bao knows %+v, %v", people, err)
	}
}

// Who blocked ana, each with the handle and the name of that moment, whatever
// they change later and whatever is forgotten of their old handles.
func testBlockers(t *testing.T, s Store) {
	st := s.Sharing()
	save := func(who kernel.OwnerID, handle, name string) {
		t.Helper()
		p := handled(who, handle)
		p.Name = name
		must(t, st.SaveProfile(ctx, p))
	}
	for _, who := range []kernel.OwnerID{"bao", "chi", "eve"} {
		save(who, string(who)+".then", "Then "+string(who))
	}
	save("dung", "", "Then dung")
	for _, who := range []kernel.OwnerID{"bao", "chi", "dung", "giang"} { // giang has no profile yet
		must(t, st.AddBlock(ctx, who, "ana", at))
	}
	must(t, st.AddBlock(ctx, "ana", "eve", at))
	save("bao", "bao.now", "Now")
	save("dung", "dung.now", "Now")
	save("giang", "giang.now", "Now")
	must(t, st.AddOldHandle(ctx, sharingdomain.NewOldHandle("bao", "bao.then", sharingdomain.HandleChanged, at.Add(time.Hour))))
	must(t, st.AddOldHandle(ctx, sharingdomain.NewOldHandle("bao", "bao.between", sharingdomain.HandleChanged, at.Add(2*time.Hour))))
	must(t, st.AllowMentions(ctx, "ana", "bao"))
	check := func(when string) { t.Helper(); blockersOfAna(t, st, when) }
	check("after the changes")
	must(t, st.AddBlock(ctx, "bao", "ana", at.Add(time.Hour)))
	check("blocked again")
	must(t, st.DropOldHandle(ctx, "bao", "bao.then"))
	check("with the first old handle dropped")
	must(t, st.PurgeOldHandles(ctx, at.Add(3*sharingdomain.UsedBeforeFor)))
	check("with every old handle forgotten")
	if got, err := st.Blockers(ctx, "chi"); err != nil || len(got) != 0 {
		t.Errorf("who blocked chi: %v, %v", got, err)
	}
	must(t, st.RemoveBlock(ctx, "bao", "ana"))
	must(t, st.AddBlock(ctx, "bao", "ana", at))
	if got, err := st.Blockers(ctx, "ana"); err != nil || got["bao"].Handle != "bao.now" || got["bao"].Name != "Now" || got["bao"].Moved {
		t.Errorf("a new block keeps what is so then: %+v, %v", got["bao"], err)
	}
}

// blockersOfAna checks who blocked ana, the handles she and chi know, and how
// the people she allowed are named.
func blockersOfAna(t *testing.T, st sharing.Store, when string) {
	t.Helper()
	got, err := st.Blockers(ctx, "ana")
	must(t, err)
	want := map[kernel.OwnerID]sharingdomain.Blocker{
		"bao":   {Handle: "bao.then", Name: "Then bao", At: at, Moved: true},
		"chi":   {Handle: "chi.then", Name: "Then chi", At: at},
		"dung":  {Name: "Then dung", At: at, Moved: true},
		"giang": {At: at, Moved: true},
	}
	if !maps.EqualFunc(got, want, func(a, b sharingdomain.Blocker) bool {
		return a.At.Equal(b.At) && a.Handle == b.Handle && a.Name == b.Name && a.Moved == b.Moved
	}) {
		t.Errorf("%s: who blocked ana %+v, want %+v", when, got, want)
	}
	now := map[kernel.OwnerID]string{"bao": "bao.now", "chi": "chi.then", "dung": "dung.now", "eve": "eve.then", "giang": "giang.now", "nobody": ""}
	known := map[kernel.OwnerID]string{"bao": "bao.then", "chi": "chi.then", "dung": "", "eve": "eve.then", "giang": "", "nobody": ""}
	for viewer, handles := range map[kernel.OwnerID]map[kernel.OwnerID]string{"ana": known, "chi": now} {
		got, err := st.HandlesFor(ctx, viewer, []kernel.OwnerID{"bao", "chi", "dung", "eve", "giang", "nobody", "bao"})
		if err != nil || !maps.Equal(got, handles) {
			t.Errorf("%s: the handles %s knows: %v, %v; want %v", when, viewer, got, err, handles)
		}
	}
	set, err := st.MentionSettings(ctx, "ana")
	if err != nil || len(set.Allowed) != 1 || set.Allowed[0].Handle != "bao.then" || set.Allowed[0].Name != "Then bao" {
		t.Errorf("%s: the people ana allowed: %+v, %v", when, set.Allowed, err)
	}
}

func testTakeHandle(t *testing.T, s Store) {
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: "bao", Email: "bao@example.com", Role: account.RoleMember, CreatedAt: at}))
	must(t, s.Sharing().SaveProfile(ctx, handled("bao", "bao")))
	take := func(handle string) (took bool) {
		must(t, s.Account().InTx(ctx, func(r account.Repo) (err error) {
			took, err = r.TakeHandle(ctx, "bao", handle, at)
			return err
		}))
		return took
	}
	if take("bao.old") || take("") {
		t.Fatal("took a handle that isn't theirs")
	}
	if !take("bao") || take("bao") {
		t.Fatal("a handle is taken once")
	}
	p, err := s.Sharing().GetProfile(ctx, "bao")
	must(t, err)
	if p.Handle != "" || p.Taken != "bao" {
		t.Fatalf("after %+v", p)
	}
	old, err := s.Sharing().OldHandlesLike(ctx, "ba0")
	must(t, err)
	if len(old) != 1 || !old[0].Held(at.Add(1000*sharingdomain.HandleHeldFor)) {
		t.Fatalf("held %+v", old)
	}
	log, err := s.Access().SecurityLog(ctx, "bao", 10)
	must(t, err)
	if len(log) != 1 || log[0].Kind != access.LogHandleRemoved || log[0].Detail != "@bao" {
		t.Fatalf("security log %+v", log)
	}
}

// A deleted account's handles stay out of reach for as long as they would
// have, and are not to be read anywhere.
func testHeldAfterDeletion(t *testing.T, s Store) {
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: owner, Email: "ana@example.com", Role: account.RoleMember, CreatedAt: at}))
	st := s.Sharing()
	must(t, st.SaveProfile(ctx, handled(owner, "ana.new")))
	for _, o := range []struct {
		handle, why string
		at          time.Time
	}{{"ana.long.ago", sharingdomain.HandleChanged, at.Add(-sharingdomain.HandleHeldFor)}, {"ana.old", sharingdomain.HandleChanged, at.Add(-time.Hour)}, {"ana.bad", sharingdomain.HandleTaken, at}} {
		must(t, st.AddOldHandle(ctx, sharingdomain.NewOldHandle(owner, o.handle, o.why, o.at)))
	}
	del := deletion
	del.Log.At = at
	_, err := s.Archive().DeleteAccount(ctx, del)
	must(t, err)
	for handle, until := range map[string]time.Duration{"ana.new": sharingdomain.HandleHeldFor, "ana.old": sharingdomain.HandleHeldFor - time.Hour,
		"ana.bad": -1, "ana.long.ago": 0} {
		old, err := st.OldHandlesLike(ctx, handle)
		must(t, err)
		switch {
		case until == 0:
			if len(old) != 0 {
				t.Errorf("%s is kept: %+v", handle, old)
			}
		case len(old) != 1 || old[0].Handle != "" || old[0].Owner != "" || !old[0].Held(at):
			t.Errorf("%s: %+v", handle, old)
		case old[0].Held(at.Add(sharingdomain.HandleHeldFor)) != (until < 0), until > 0 && !old[0].Until.Equal(at.Add(until)):
			t.Errorf("%s is held until %v", handle, old[0].Until)
		}
	}
	if inUse(t, s, "ana.new", "x") {
		t.Error("the profile is still there")
	}
}

// joining is accounts whose first look, one per call, waits until all came,
// so that as many handles as calls are made at once.
type joining struct {
	publicMode
	all   *sync.WaitGroup
	looks *atomic.Int32
}

func (j joining) Get(_ context.Context, id kernel.OwnerID) (*account.Account, error) {
	if j.looks.Add(1) <= raceCalls { // later looks come once all are here
		j.all.Done()
		j.all.Wait()
	}
	return &account.Account{ID: id, Email: "mai.tran@example.com"}, nil
}

func handleService(s Store, a sharing.Accounts) *sharing.Service {
	return sharing.NewService(sharing.Deps{Store: s.Sharing(), Clock: kernel.NewFakeClock(at), Publisher: eventlog.NewBus(0), Accounts: a})
}

// One account that opens the app in many places at once has one handle kept;
// many accounts with the same address before the @ have one each.
func testHandleMadeOnceRace(t *testing.T, s Store) {
	for _, same := range []bool{true, false} {
		ids := make([]kernel.OwnerID, raceCalls)
		for i := range ids {
			if ids[i] = "o_same"; !same {
				ids[i] = kernel.OwnerID(fmt.Sprintf("o_many_%d", i))
			}
			if !same || i == 0 {
				must(t, s.Account().CreateAccount(ctx, &account.Account{ID: ids[i], Email: string(ids[i]) + "@example.com", Role: account.RoleMember, CreatedAt: at}))
			}
		}
		all := &sync.WaitGroup{}
		all.Add(raceCalls)
		svc := handleService(s, joining{all: all, looks: &atomic.Int32{}})
		got, errs := make([]string, raceCalls), make([]error, raceCalls)
		parallel(func(i int) {
			p, err := svc.People(ctx, ids[i])
			got[i], errs[i] = p.Suggested, err
		})
		for i, err := range errs {
			if err != nil || got[i] == "" {
				t.Fatalf("call %d: %q, %v", i, got[i], err)
			}
		}
		slices.Sort(got)
		if n := len(slices.Compact(slices.Clone(got))); same && n != 1 || !same && n != raceCalls {
			t.Fatalf("one account: %v, %d handles: %v", same, n, got)
		}
	}
}

// Of many people who press Continue with the same handle, or one that looks
// like it, one gets it.
func testHandleClaimRace(t *testing.T, s Store) {
	svc := handleService(s, publicMode{})
	for i := range raceCalls {
		who := fmt.Sprintf("o_%d", i)
		must(t, s.Account().CreateAccount(ctx, &account.Account{ID: kernel.OwnerID(who), Email: who + "@example.com", Role: account.RoleMember, CreatedAt: at}))
		must(t, s.Sharing().SaveProfile(ctx, handled(kernel.OwnerID(who), "")))
	}
	errs := make([]error, raceCalls)
	parallel(func(i int) {
		handle := []string{"mai1", "mail", "mai.l"}[i%3]
		_, errs[i] = svc.SetPeople(ctx, kernel.OwnerID(fmt.Sprintf("o_%d", i)), sharing.PeopleInput{Handle: &handle})
	})
	won := 0
	for i, err := range errs {
		switch {
		case err == nil:
			won++
		case !kernel.HasReason(err, kernel.ReasonHandleNotFree):
			t.Fatalf("call %d: %v", i, err)
		}
	}
	if won != 1 {
		t.Fatalf("%d people got it", won)
	}
}
