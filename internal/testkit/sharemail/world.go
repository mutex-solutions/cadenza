// Package sharemail checks, on both storage engines, which emails still go out
// when their mail server comes back: none that is no longer true, and every
// other one once. Time is that of testing/synctest.
package sharemail

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/sealed"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const baseURL = "https://cadenza.test"

// server is a mail server that is away while away is set.
type server struct {
	away  atomic.Bool
	tries atomic.Int64
	mu    sync.Mutex
	mails []account.Mail
	last  string // the text of the last try
}

func (*server) Enabled() bool    { return true }
func (*server) Configured() bool { return true }

func (p *server) Send(_ context.Context, m account.Mail) error {
	p.tries.Add(1)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.last = m.Text
	if p.away.Load() {
		return fmt.Errorf("made-up: %w", account.ErrTryLater)
	}
	p.mails = append(p.mails, m)
	return nil
}

// took is every email the server took.
func (p *server) took() []account.Mail {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.mails)
}

// lastText is the text of the last email tried.
func (p *server) lastText() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.last
}

// codes is server for sign-in.
type codes struct{ *server }

func (c codes) Send(ctx context.Context, m access.Mail) error {
	return c.server.Send(ctx, account.Mail{To: m.To, Subject: m.Subject, Text: m.Text})
}

// database is a store that can't be read at one moment while it is away.
type database struct {
	sharing.Store
	away  atomic.Bool
	hangs atomic.Bool // and gives no answer at all
}

func (d *database) InRead(ctx context.Context, fn func(sharing.Repo) error) error {
	if d.hangs.Load() {
		<-ctx.Done()
		return ctx.Err()
	}
	if d.away.Load() {
		return errors.New("made-up: the database is away")
	}
	return d.Store.InRead(ctx, fn)
}

// signinDatabase is database for sign-in.
type signinDatabase struct {
	access.Store
	away  atomic.Bool
	hangs atomic.Bool
}

func (d *signinDatabase) InRead(ctx context.Context, fn func(access.Repo) error) error {
	if d.hangs.Load() {
		<-ctx.Done()
		return ctx.Err()
	}
	if d.away.Load() {
		return errors.New("made-up: the database is away")
	}
	return d.Store.InRead(ctx, fn)
}

// world is one Public server that emails through mail.
type world struct {
	store    storetest.Store
	db       *database
	signinDB *signinDatabase
	mail     *server
	down     sync.Map // links an admin took down
	log      bytes.Buffer
	accounts *account.Service
	library  *library.Service
	sharing  *sharing.Service
	signin   *access.Signin
	root     kernel.OwnerID
	n        int
}

func newWorld(t *testing.T, s storetest.Store) *world {
	t.Helper()
	clock, bus, blobs := kernel.SystemClock{}, eventlog.NewBus(0), testkit.NewBlobs()
	w := &world{store: s, db: &database{Store: s.Sharing()}, signinDB: &signinDatabase{Store: s.Access()}, mail: &server{}}
	w.accounts = account.NewService(account.Deps{Store: s.Account(), Settings: s.Settings(), Mailer: w.mail, Archive: s.Archive(), Blobs: blobs,
		Sweeper: files.NewDropper(s.Files(), blobs), Remover: sharing.NewTakedowns(s.Sharing(), clock), Bus: bus, Renderer: testkit.Markdown{},
		Clock: clock, Config: account.Config{FairUseOff: true, PublicURL: baseURL, ModeEnv: account.ModePublic}})
	w.signin = access.NewSignin(access.SigninDeps{Store: w.signinDB, Clock: clock, Pub: bus, Mailer: codes{w.mail}, BaseURL: baseURL,
		Gate: w.accounts, Invites: w.accounts, OpenSignup: true})
	w.accounts.UseInviteSignIn(w.signin.CanAcceptInvites)
	must(t, w.accounts.Load(t.Context()))
	fs := files.NewService(s.Files(), blobs, clock)
	w.library = library.NewService(library.Deps{Store: s.Library(), Files: fs, Renderer: testkit.Markdown{}, Clock: clock, Publisher: bus, BaseURL: baseURL})
	sealer, err := sealed.New(bytes.Repeat([]byte{7}, sealed.KeySize))
	must(t, err)
	w.sharing = sharing.NewService(sharing.Deps{Store: w.db, Artifacts: w.library, Files: fs, Renderer: testkit.Markdown{}, Mailer: w.mail,
		Sealer: sealer, Accounts: w.accounts, Clock: clock, Publisher: bus, BaseURL: baseURL, Log: slog.New(slog.NewTextHandler(&w.log, nil)),
		NewcomersCanJoin: func(context.Context) (bool, error) { return true, nil }})
	w.sharing.UseTakedowns(func(link string) bool { _, down := w.down.Load(strings.TrimPrefix(link, baseURL)); return down })
	w.root = w.person(t, "zoey", account.RoleOwner)
	must(t, s.Access().CreateOwner(t.Context(), &accessdomain.Owner{ID: w.root, CreatedAt: clock.Now()}))
	return w
}

// person makes an account with the handle and the email handle@example.com.
func (w *world) person(t *testing.T, handle, role string) kernel.OwnerID {
	t.Helper()
	a, err := w.accounts.Create(t.Context(), account.NewAccount{Email: handle + "@example.com", Name: handle, Role: role})
	must(t, err)
	_, err = w.sharing.SetPeople(t.Context(), a.ID, sharing.PeopleInput{Handle: &handle})
	must(t, err)
	return a.ID
}

// scene is a sender with an artifact, somebody with an account, and an address
// without one: new people each time.
type scene struct {
	*world
	ana, bao kernel.OwnerID
	baoName  string
	fresh    string // the address nobody has
	artifact string
	// link is the id of the mailed link of what was given last, sent the id
	// of the copy or page sent last.
	link, sent string
	to         string // whom the last of them was for
}

func (w *world) scene(t *testing.T) *scene {
	t.Helper()
	w.n++
	x := &scene{world: w, baoName: fmt.Sprintf("bao%d", w.n), fresh: fmt.Sprintf("new%d@example.net", w.n)}
	x.ana, x.bao = w.person(t, fmt.Sprintf("ana%d", w.n), account.RoleMember), w.person(t, x.baoName, account.RoleMember)
	d, err := w.library.SaveDraft(t.Context(), x.ana, library.DraftInput{Title: "Made-up", Body: "one"})
	must(t, err)
	note, err := w.library.PublishDraft(t.Context(), x.ana, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	x.artifact = note.ArtifactID
	return x
}

func (x *scene) baoMail() string { return x.baoName + "@example.com" }

func (x *scene) give(t *testing.T, to, role string, in sharing.GiveInput) error {
	t.Helper()
	in.To, in.Role, x.to = to, role, to
	out, err := x.sharing.Give(t.Context(), library.Caller{Account: x.ana}, x.artifact, in)
	if err == nil {
		x.link = out.With.LinkID
	}
	return err
}

func (x *scene) gives(t *testing.T, to string) {
	t.Helper()
	must(t, x.give(t, to, librarydomain.RoleView, sharing.GiveInput{}))
}

func (x *scene) sends(t *testing.T, to string) {
	t.Helper()
	x.to = to
	out, err := x.sharing.Send(t.Context(), x.ana, x.artifact, sharing.SendInput{To: to})
	must(t, err)
	x.sent = out.ID
}

func (x *scene) tells(t *testing.T, to string) {
	t.Helper()
	h, err := x.sharing.PublishHere(t.Context(), x.ana)
	must(t, err)
	page, err := x.sharing.Publish(t.Context(), x.ana, x.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	x.sent = page.ID
	_, err = x.sharing.TellPage(t.Context(), x.ana, page.ID, sharing.PageTellInput{To: to})
	must(t, err)
}

// who is how the owner names whom the artifact was given to.
func (x *scene) who() string {
	if x.link != "" {
		return x.link
	}
	return string(x.bao)
}

func (x *scene) sets(t *testing.T, in sharing.PersonSet) {
	t.Helper()
	_, err := x.sharing.SetSharePerson(t.Context(), library.Caller{Account: x.ana}, x.artifact, x.who(), in)
	must(t, err)
}

func (x *scene) suspends(t *testing.T, who kernel.OwnerID, on bool) {
	t.Helper()
	must(t, x.accounts.Suspend(t.Context(), x.root, who, account.SuspendInput{Suspended: on}))
}

func (x *scene) deletes(t *testing.T, who kernel.OwnerID) {
	t.Helper()
	a, err := x.accounts.Get(t.Context(), who)
	must(t, err)
	must(t, x.accounts.DeleteMember(t.Context(), x.root, who, a.Email))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
