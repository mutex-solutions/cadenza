package dataset

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/markdown"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Store is what both database engines provide that the generator needs.
type Store interface {
	Access() access.Store
	Library() library.Store
	Permission() permission.Store
	Files() files.Repo
	Catalog() catalogdomain.Repo
	Account() account.Store
	Sharing() sharing.Store
	Settings() sqlstore.Settings
}

// start is the generated library's first moment; the clock moves forward a
// few minutes per artifact from here.
var start = time.Date(2026, 1, 5, 8, 0, 0, 0, time.UTC)

type services struct {
	clock   *kernel.FakeClock
	access  *access.Service
	signin  *access.Signin
	library *library.Service
	catalog *catalog.Service
	blobs   *knownBlobs
	files   files.Repo
	account *account.Service
	sharing *sharing.Service
}

func wire(st Store) *services {
	clock := kernel.NewFakeClock(start)
	bus := eventlog.NewBus(0) // nobody subscribes; the server seeds its own bus from the log
	blobs := &knownBlobs{sizes: map[string]int64{}}
	md := markdown.New()
	fileSvc := files.NewService(st.Files(), blobs, clock)
	catSvc := catalog.NewService(st.Catalog(), md, clock)
	accessSvc := access.NewService(st.Access(), clock, bus)
	// People can only send to each other on a Public server. The benchmark
	// serves the library in Local mode: the mode isn't stored, and the
	// library reads what was received the same way in both.
	accounts := account.NewService(account.Deps{Store: st.Account(), Settings: st.Settings(), Clock: clock,
		Config: account.Config{DefaultMode: account.ModePublic}})
	return &services{
		clock:   clock,
		access:  accessSvc,
		signin:  access.NewSignin(access.SigninDeps{Store: st.Access(), Clock: clock, Pub: bus}),
		catalog: catSvc,
		library: library.NewService(library.Deps{Store: st.Library(), Files: fileSvc, Templates: catSvc, Renderer: md,
			Clock: clock, Publisher: bus, BaseURL: "http://bench.invalid", Sessions: accessSvc,
			Permissions: permission.NewService(permission.Deps{Store: st.Permission(), Artifacts: library.Artifacts{Store: st.Library()},
				Sessions: accessSvc, Clock: clock, Publisher: bus})}),
		blobs:   blobs,
		files:   st.Files(),
		account: accounts,
		sharing: sharing.NewService(sharing.Deps{Store: st.Sharing(), Files: fileSvc, Renderer: md, Accounts: accounts, Clock: clock,
			Publisher: bus, BaseURL: "http://bench.invalid"}),
	}
}

// knownBlobs is object storage that holds exactly the files the generator
// says it holds. File bytes never pass through the server, so the library
// only needs their metadata to be valid.
type knownBlobs struct {
	mu     sync.Mutex
	sizes  map[string]int64
	proofs map[string]string
}

func (b *knownBlobs) add(ref media.FileRef) {
	b.mu.Lock()
	b.sizes[ref.SHA256] = ref.Size
	b.mu.Unlock()
}

// prove records uploadID as the proof that an upload wrote sha.
func (b *knownBlobs) prove(sha, uploadID string) {
	b.mu.Lock()
	if b.proofs == nil {
		b.proofs = map[string]string{}
	}
	b.proofs[sha] = uploadID
	b.mu.Unlock()
}

// VerifiesHash is true: the generator stores files by their real hashes.
func (b *knownBlobs) VerifiesHash() bool { return true }

func (b *knownBlobs) PresignPut(_ context.Context, _ string, ref media.FileRef, _ time.Duration) (files.Upload, error) {
	return files.Upload{SHA256: ref.SHA256, URL: "http://bench.invalid/put/" + ref.SHA256, Method: "PUT"}, nil
}

func (b *knownBlobs) PresignGet(_ context.Context, sha, _, name string, _ time.Duration) (files.FileURL, error) {
	return files.FileURL{URL: "http://bench.invalid/get/" + sha + "/" + name}, nil
}

// ReadBlob: the benchmark keeps no bytes.
func (b *knownBlobs) ReadBlob(_ context.Context, sha string) (io.ReadCloser, error) {
	return nil, kernel.NotFound("file %s is not stored", sha)
}

func (b *knownBlobs) Stat(_ context.Context, sha string) (int64, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, ok := b.sizes[sha]
	return n, ok, nil
}

func (b *knownBlobs) UploadProof(_ context.Context, sha string) (int64, string, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, ok := b.sizes[sha]
	return n, b.proofs[sha], ok, nil
}

func (b *knownBlobs) Delete(_ context.Context, sha string) error {
	b.mu.Lock()
	delete(b.sizes, sha)
	delete(b.proofs, sha)
	b.mu.Unlock()
	return nil
}
