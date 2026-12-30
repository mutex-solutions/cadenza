package storetest

// Every two of the changes that lock accounts, sessions and artifacts, at the
// same moment and many times: none waits for the other for ever.

import (
	"errors"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// pairWorld has two admins and a member with an agent; every round begins with
// all three as they were. The first admin has an agent too, and what each of
// the two agents made is shared with the other's person.
type pairWorld struct {
	s             Store
	one, two, who kernel.OwnerID
	a             library.Actor
	draft, thread string
	ones          library.Actor // the first admin's agent, whose work is ofOne
	ofOne         string
	admins        *account.Service
	signin        *access.Signin
	lib           *library.Service
	agents        *library.Service
	svc           raceServices
	sharing       *sharing.Service
}

func newPairWorld(s Store, n int) *pairWorld {
	at := strconv.Itoa(n)
	w := &pairWorld{s: s, one: kernel.OwnerID("o_one" + at), two: kernel.OwnerID("o_two" + at), who: kernel.OwnerID("o_who" + at), svc: newRaceServices(s)}
	w.admins = adminService(s, s.Account())
	w.signin = access.NewSignin(access.SigninDeps{Store: s.Access(), Clock: kernel.NewFakeClock(t0), Pub: eventlog.NewBus(0)})
	w.lib, w.agents = libraryOver(s.Library()), libraryWith(s.Library(), w.svc)
	w.sharing = sharing.NewService(sharing.Deps{Store: s.Sharing(), Artifacts: w.lib, Files: newFileWorld(s).files, Renderer: plainText{},
		Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0), Accounts: publicMode{}})
	return w
}

// reset makes the accounts, a new session, a draft and an artifact.
func (w *pairWorld) reset() error {
	for id, role := range map[kernel.OwnerID]string{w.one: account.RoleAdmin, w.two: account.RoleAdmin, w.who: account.RoleMember} {
		_, err := w.s.Account().GetAccount(ctx, id)
		if kernel.Is(err, kernel.KindNotFound) {
			err = w.s.Account().CreateAccount(ctx, &account.Account{ID: id, Email: string(id) + "@example.com", Role: role, CreatedAt: t0})
		}
		if err == nil {
			err = w.s.Account().InTx(ctx, func(r account.Repo) error {
				if _, err := r.SetRole(ctx, id, role); err != nil {
					return err
				}
				_, err := r.SetSuspended(ctx, id, nil)
				return err
			})
		}
		if err != nil {
			return err
		}
	}
	var err error
	if w.a, w.thread, err = w.agentOf(w.who, w.one); err != nil {
		return err
	}
	if w.ones, w.ofOne, err = w.agentOf(w.one, w.who); err != nil {
		return err
	}
	d, err := w.lib.SaveDraft(ctx, w.who, library.DraftInput{Title: "Notes", Body: "one"})
	w.draft = d.ID
	return err
}

// agentOf is a new agent of person's and an artifact it made, which other may
// change with their agents.
func (w *pairWorld) agentOf(person, other kernel.OwnerID) (library.Actor, string, error) {
	name := kernel.NewID("x")
	m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: person, Name: name, KeyHash: kernel.NewID("k"), CreatedAt: t0, LastSeenAt: t0}
	as := &accessdomain.AgentSession{ID: kernel.NewID("s"), Owner: person, MachineID: m.ID, Agent: "codex", ExternalID: name, KeyHash: kernel.NewID("k"),
		CreatedAt: t0, LastUsedAt: t0}
	a := library.Actor{Owner: person, SessionID: as.ID, MachineID: m.ID, Agent: "codex"}
	if err := orNil(w.s.Access().CreateMachine(ctx, m), w.s.Access().CreateAgentSession(ctx, as)); err != nil {
		return a, "", err
	}
	th := library.NewThread(a, "Plan", t0)
	seq, err := th.AddPost(t0)
	if err != nil {
		return a, "", err
	}
	share := opened(person, th.ID, other)
	share.Role = librarydomain.RoleEdit
	return a, th.ID, errors.Join(w.s.Sharing().SaveProfile(ctx, handled(person, "h"+string(person)[2:])), w.s.Library().CreateThread(ctx, th),
		w.s.Library().CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: person, ThreadID: th.ID, Seq: seq, Summary: "x", SessionID: as.ID,
			RetryID: "r1", CreatedAt: t0}),
		w.s.Permission().SetLevel(ctx, person, permissiondomain.LevelEverything, t0),
		w.s.Sharing().SaveSharePerson(ctx, share))
}

// comment has an agent comment on what another person's agent made.
func (w *pairWorld) comment(a library.Actor, on string) error {
	x, err := w.agents.Resolve(ctx, library.Caller{Account: a.Owner, SessionID: a.SessionID}, on, librarydomain.RoleEdit)
	if err != nil {
		return err
	}
	_, err = w.agents.SharedComment(ctx, x, "Hi")
	return err
}

func (w *pairWorld) post(thread string, qs ...library.PostQuestion) error {
	_, err := w.agents.Show(ctx, w.a, library.ShowInput{ThreadID: thread, NewThread: thread == "", Title: "Plan", RetryID: thread + strconv.Itoa(len(qs)),
		Attachments: noteData("x"), Questions: qs})
	return err
}

var pairActs = []struct {
	name string
	do   func(w *pairWorld) error
}{
	{"delete the member", func(w *pairWorld) error {
		return w.admins.DeleteMember(ctx, w.one, w.who, string(w.who)+"@example.com")
	}},
	{"suspend the member", func(w *pairWorld) error {
		return w.admins.Suspend(ctx, w.two, w.who, account.SuspendInput{Suspended: true})
	}},
	{"limit the member", func(w *pairWorld) error {
		return w.admins.SetQuota(ctx, w.one, w.who, account.QuotaInput{MaxArtifacts: 1000})
	}},
	{"make the member an admin", func(w *pairWorld) error { return w.admins.SetRole(ctx, w.two, w.who, account.RoleAdmin) }},
	{"demote the first admin", func(w *pairWorld) error { return w.admins.SetRole(ctx, chief, w.one, account.RoleMember) }},
	{"delete the second admin", func(w *pairWorld) error {
		return w.admins.DeleteMember(ctx, chief, w.two, string(w.two)+"@example.com")
	}},
	{"change sign-in settings", func(w *pairWorld) error {
		_, err := w.signin.ChangeSettings(ctx, &accessdomain.Principal{Role: accessdomain.RoleAdmin, Owner: w.one}, access.SigninSettingsChange{})
		return err
	}},
	{"save a new draft", func(w *pairWorld) error {
		_, err := w.lib.SaveDraft(ctx, w.who, library.DraftInput{Title: "New", Body: "x"})
		return err
	}},
	{"publish a draft", func(w *pairWorld) error {
		_, err := w.lib.PublishDraft(ctx, w.who, library.PublishDraftInput{ID: w.draft})
		return err
	}},
	{"post something new", func(w *pairWorld) error { return w.post("") }},
	{"post a version that asks", func(w *pairWorld) error { return w.post(w.thread, library.PostQuestion{Text: "Which?"}) }},
	{"end the session", func(w *pairWorld) error { return w.svc.access.RevokeSession(ctx, w.who, w.a.SessionID) }},
	{"remove the computer", func(w *pairWorld) error { return w.svc.access.RemoveMachine(ctx, w.who, w.a.MachineID) }},
	{"say it is ready", func(w *pairWorld) error { _, err := w.agents.Done(ctx, w.a, w.thread, "Ready"); return err }},
	{"archive it", func(w *pairWorld) error { return w.agents.Archive(ctx, w.a, w.thread) }},
	{"comment on the first admin's work", func(w *pairWorld) error { return w.comment(w.a, w.ofOne) }},
	{"the first admin's agent comments", func(w *pairWorld) error { return w.comment(w.ones, w.thread) }},
	{"receive a copy", func(w *pairWorld) error {
		_, err := w.sharing.Receive(ctx, &sharingdomain.HostKey{ID: "hk_1", Owner: w.who},
			sharing.IncomingCopy{Audience: sharingdomain.AudiencePublic, Content: sharing.CopyContent{Title: "Plan", Kind: "post", Version: 1}})
		return err
	}},
	{"save a block", func(w *pairWorld) error {
		return w.s.Catalog().Change(ctx, w.who, func(c catalogdomain.Writer) error {
			return c.CreateBlock(ctx, &catalogdomain.Stored{Owner: w.who, Name: kernel.NewID("b"), Version: 1, Source: "x", Definition: []byte("{}"), CreatedAt: t0})
		})
	}},
}

// AllPairs runs every two changes of one world at once, rounds times each, on
// several worlds side by side. A change may be refused, as the other one came
// first; it never fails because the database gave up on it.
func AllPairs(t *testing.T, s Store, worlds, rounds int) {
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: chief, Email: "chief@example.com", Role: account.RoleOwner, CreatedAt: t0}))
	type job struct{ a, b int }
	jobs := make(chan job)
	done := make([]atomic.Int64, len(pairActs)) // how often each was carried out
	var wg sync.WaitGroup
	first := newPairWorld(s, 0)
	must(t, first.reset())
	for n := range worlds {
		w := newPairWorld(s, n)
		wg.Go(func() {
			for j := range jobs {
				if err := w.meet(j.a, j.b, done); err != nil {
					t.Error(err)
				}
			}
		})
	}
	for range rounds {
		for a := range pairActs {
			for b := a; b < len(pairActs); b++ {
				jobs <- job{a, b}
			}
		}
	}
	close(jobs)
	wg.Wait()
	for i, act := range pairActs {
		if done[i].Load() == 0 {
			t.Errorf("%s was refused every time, so nothing is shown: %v", act.name, act.do(first))
		}
	}
}

func (w *pairWorld) meet(a, b int, done []atomic.Int64) error {
	if err := w.reset(); err != nil {
		return fmt.Errorf("begin a round: %w", err)
	}
	var errs [2]error
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, act := range []int{a, b} {
		wg.Go(func() { <-start; errs[i] = pairActs[act].do(w) })
	}
	close(start)
	wg.Wait()
	for i, act := range []int{a, b} {
		err := errs[i]
		if err == nil {
			done[act].Add(1)
		} else if !refusedAs(err, []kernel.Kind{kernel.KindUnauthorized, kernel.KindForbidden, kernel.KindNotFound, kernel.KindConflict, kernel.KindInvalid}) {
			return fmt.Errorf("%s, while %s: %w", pairActs[act].name, pairActs[a+b-act].name, err)
		}
	}
	return nil
}
