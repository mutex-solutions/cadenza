package testkit

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/links"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Env is a fully wired set of services.
type Env struct {
	Store      *sqlite.Store
	Clock      *kernel.FakeClock
	Bus        *eventlog.Bus
	Blobs      *Blobs
	Push       *Push
	Access     *access.Service
	Signin     *access.Signin
	Accounts   *account.Service
	Mail       *Mails // accounts' mail: invites
	SigninMail *Mail  // sign-in's mail: email links
	Library    *library.Service
	Permission *permission.Service
	Files      *files.Service
	Catalog    *catalog.Service
	Notify     *notify.Service
	FileShare  *fileshare.Service
	Legal      *legal.Service
	Links      *links.Service
	Sharing    *sharing.Service
	BaseURL    string
}

// Start is the fake clock's start time.
var Start = time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)

// New builds an Env with an empty database.
func New(t testing.TB) *Env {
	t.Helper()
	st, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	e := &Env{Store: st, Clock: kernel.NewFakeClock(Start), Bus: eventlog.NewBus(0), Blobs: NewBlobs(), Push: &Push{Name: "webpush"},
		BaseURL: "https://cadenza.test"}
	e.Mail = &Mails{}
	dropper := files.NewDropper(st.Files(), e.Blobs)
	e.Accounts = e.newAccounts(t, account.Config{PublicURL: e.BaseURL}, dropper)
	e.Access = access.NewService(st.Access(), e.Clock, e.Bus)
	e.SigninMail = &Mail{}
	e.Signin = access.NewSignin(access.SigninDeps{Store: st.Access(), Clock: e.Clock, Pub: e.Bus, Mailer: e.SigninMail, BaseURL: e.BaseURL, Gate: e.Accounts})
	e.Access.UseGate(e.Accounts)
	e.Files = files.NewService(st.Files(), e.Blobs, e.Clock)
	e.Files.UseDropper(dropper)
	e.Files.UseQuota(e.Accounts)
	e.Catalog = catalog.NewService(st.Catalog(), Markdown{}, e.Clock)
	e.Permission = permission.NewService(permission.Deps{Store: st.Permission(), Artifacts: library.Artifacts{Store: st.Library()},
		Clock: e.Clock, Publisher: e.Bus})
	e.Library = library.NewService(library.Deps{Store: st.Library(), Files: e.Files, Templates: e.Catalog, Renderer: Markdown{},
		Clock: e.Clock, Publisher: e.Bus, Permissions: e.Permission, Sessions: e.Access, Quota: e.Accounts, BaseURL: e.BaseURL})
	legalSvc, err := legal.NewService(context.Background(), legal.Deps{Store: st.Legal(), Clock: e.Clock,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Hosts: []string{"cadenza.test"}})
	if err != nil {
		t.Fatal(err)
	}
	e.Legal = legalSvc
	e.FileShare = fileshare.NewService(fileshare.Deps{Library: e.Library, Files: e.Files, Blobs: e.Blobs, Settings: st.Settings(),
		Clock: e.Clock, Key: ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)), TempDir: t.TempDir(), Quota: e.Accounts})
	e.wireSharing()
	e.Notify = notify.NewService(notify.Deps{Repo: st.Notify(), Senders: []notify.Sender{e.Push}, Describe: usecase.Describer(e.Library, e.Sharing), Counter: e.Library,
		Events: st.Events(), Clock: e.Clock, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), VAPIDPublicKey: "vapid-public", SignIns: e.Access})
	e.Links = links.NewService([]string{strings.TrimPrefix(e.BaseURL, "https://")}, e.Library, usecase.LinkCopies(e.Sharing))
	return e
}

// Markdown is a trivial renderer: escaped text in a paragraph.
type Markdown struct{}

// Render escapes md into one paragraph.
func (Markdown) Render(md string) string { return "<p>" + html.EscapeString(md) + "</p>" }

// Owner sets up the owner and returns their id and a web session token.
func (e *Env) Owner(t testing.TB) (kernel.OwnerID, string) {
	t.Helper()
	ctx := context.Background()
	if err := e.Access.Setup(ctx, "correct horse battery"); err != nil && !kernel.Is(err, kernel.KindConflict) {
		t.Fatal(err)
	}
	g, _, err := e.Signin.PasswordLogin(ctx, access.Client{}, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	tok := g.Token
	p, err := e.Access.Authenticate(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	return p.Owner, tok
}

// Machine pairs a machine named name and returns its key.
func (e *Env) Machine(t testing.TB, name string) string {
	t.Helper()
	ctx := context.Background()
	owner, _ := e.Owner(t)
	start, err := e.Access.PairStart(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.PairApprove(ctx, owner, start.Code, name); err != nil {
		t.Fatal(err)
	}
	poll, err := e.Access.PairPoll(ctx, start.PairID, start.Secret)
	if err != nil {
		t.Fatal(err)
	}
	return poll.MachineKey
}

// Session mints a session key on a machine and returns the key and the
// library actor it acts as.
func (e *Env) Session(t testing.TB, machineKey, agentSessionID string) (string, library.Actor) {
	t.Helper()
	ctx := context.Background()
	m, err := e.Access.Authenticate(ctx, machineKey)
	if err != nil {
		t.Fatal(err)
	}
	out, err := e.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: agentSessionID})
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.Access.Authenticate(ctx, out.SessionKey)
	if err != nil {
		t.Fatal(err)
	}
	return out.SessionKey, library.Actor{Owner: p.Owner, SessionID: p.SessionID, MachineID: p.MachineID, MachineName: p.MachineName, Agent: p.Agent}
}

// Upload stores bytes the way the server owner's app does: it asks to
// upload (once the owner is set up), then puts them in the fake blob store.
// It returns their reference. A refused upload shows up when the file is
// posted, as "not uploaded".
func (e *Env) Upload(name, contentType string, data []byte) media.FileRef {
	sum := sha256.Sum256(data)
	ref := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Type: contentType, Name: name}
	ctx := context.Background()
	if o, err := e.Store.Access().GetOwner(ctx); err == nil {
		if _, err := e.Files.PrepareUpload(ctx, o.ID, []media.FileRef{ref}); err != nil {
			return ref
		}
	}
	e.Blobs.Put(ref.SHA256, data)
	return ref
}

// UploadAs stores data the way agent a's CLI does: it asks to upload, then
// puts the bytes. Its post then makes a the uploader of a file nobody had
// posted; an agent may post only such files or files it can read.
func (e *Env) UploadAs(t testing.TB, a library.Actor, name, contentType string, data []byte) media.FileRef {
	t.Helper()
	sum := sha256.Sum256(data)
	ref := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Type: contentType, Name: name}
	if _, err := e.Library.AgentPrepareUpload(context.Background(), a, []media.FileRef{ref}); err != nil {
		t.Fatal(err)
	}
	e.Blobs.Put(ref.SHA256, data)
	return ref
}

// Blobs is an in-memory files.BlobStore. Signed links point at URL, which
// tests may set to an httptest server running Handler so clients can really
// PUT and GET bytes.
type Blobs struct {
	mu   sync.Mutex
	objs map[string][]byte
	Down bool
	URL  string
}

// Handler serves PUT <URL>/put/<sha> (checking the hash) and GET <URL>/get/<sha>/<name>.
func (b *Blobs) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
		switch {
		case r.Method == http.MethodPut && len(parts) == 2 && parts[0] == "put":
			data, _ := io.ReadAll(r.Body)
			sum := sha256.Sum256(data)
			if hex.EncodeToString(sum[:]) != parts[1] {
				http.Error(w, "BadDigest", http.StatusBadRequest)
				return
			}
			b.Put(parts[1], data)
		case r.Method == http.MethodGet && len(parts) >= 2 && parts[0] == "get":
			data, ok := b.Get(parts[1])
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Write(data)
		default:
			http.Error(w, "bad request", http.StatusBadRequest)
		}
	})
}

func (b *Blobs) base() string {
	if b.URL != "" {
		return b.URL
	}
	return "https://blobs.test"
}

// NewBlobs returns an empty in-memory blob store.
func NewBlobs() *Blobs { return &Blobs{objs: map[string][]byte{}} }

// Put stores data under sha, as if uploaded.
func (b *Blobs) Put(sha string, data []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.objs[sha] = data
}

// Get returns the bytes stored under sha.
func (b *Blobs) Get(sha string) ([]byte, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	d, ok := b.objs[sha]
	return d, ok
}

// ReadBlob opens the bytes stored under sha.
func (b *Blobs) ReadBlob(_ context.Context, sha string) (io.ReadCloser, error) {
	d, ok := b.Get(sha)
	if !ok {
		return nil, kernel.NotFound("file %s is not stored", sha)
	}
	return io.NopCloser(bytes.NewReader(d)), nil
}

// WriteBlob stores bytes under sha when they hash to it and are size long.
func (b *Blobs) WriteBlob(_ context.Context, sha string, size int64, r io.Reader) error {
	d, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(d)
	if int64(len(d)) != size || hex.EncodeToString(sum[:]) != sha {
		return kernel.Invalid("bytes do not match %s", sha)
	}
	b.Put(sha, d)
	return nil
}

// VerifiesHash is true, like disk and S3 storage with checksums.
func (b *Blobs) VerifiesHash() bool { return true }

// PresignPut returns a fake upload link for ref.
func (b *Blobs) PresignPut(_ context.Context, ref media.FileRef, ttl time.Duration) (files.Upload, error) {
	if b.Down {
		return files.Upload{}, kernel.Unavailable("down")
	}
	return files.Upload{SHA256: ref.SHA256, URL: b.base() + "/put/" + ref.SHA256, Method: "PUT",
		Headers: map[string]string{"Content-Type": ref.Type}}, nil
}

// PresignGet returns a fake download link for sha.
func (b *Blobs) PresignGet(_ context.Context, sha, typ, name string, ttl time.Duration) (files.FileURL, error) {
	if b.Down {
		return files.FileURL{}, kernel.Unavailable("down")
	}
	return files.FileURL{URL: b.base() + "/get/" + sha + "/" + name}, nil
}

// Stat reports the size of sha and whether it is stored.
func (b *Blobs) Stat(_ context.Context, sha string) (int64, bool, error) {
	if b.Down {
		return 0, false, kernel.Unavailable("down")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	d, ok := b.objs[sha]
	return int64(len(d)), ok, nil
}

// Push is a recording notify.Sender.
type Push struct {
	Name string
	mu   sync.Mutex
	Sent []notify.Message
	Gone bool
	Fail error
}

// Provider returns the fake provider's name.
func (p *Push) Provider() string { return p.Name }

// Send records msg, or fails as configured by Fail and Gone.
func (p *Push) Send(_ context.Context, _ json.RawMessage, msg notify.Message) (notify.Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Fail != nil {
		return notify.Result{}, p.Fail
	}
	p.Sent = append(p.Sent, msg)
	return notify.Result{Gone: p.Gone}, nil
}

// Messages returns a copy of what was sent.
func (p *Push) Messages() []notify.Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]notify.Message(nil), p.Sent...)
}

// Delete removes sha's bytes.
func (b *Blobs) Delete(_ context.Context, sha string) error {
	if b.Down {
		return kernel.Unavailable("down")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.objs, sha)
	return nil
}
