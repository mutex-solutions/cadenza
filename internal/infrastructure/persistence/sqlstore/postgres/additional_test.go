package postgres

import (
	"context"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// storedFiles is library.Files for service tests over the real store.
type storedFiles struct{ library.Files }

func (storedFiles) Confirm(context.Context, kernel.OwnerID, []media.FileRef) error { return nil }
func (storedFiles) ConfirmWith(_ context.Context, _ kernel.OwnerID, _ []media.FileRef, store func(files.RecordFiles) error) error {
	return store(func(context.Context, files.Recorder) error { return nil })
}
func (f storedFiles) ConfirmFor(ctx context.Context, _, owner kernel.OwnerID, refs []media.FileRef, store func(files.RecordFiles) error) error {
	return f.ConfirmWith(ctx, owner, refs, store)
}
func (storedFiles) DownloadURL(context.Context, kernel.OwnerID, string, string) (files.FileURL, error) {
	return files.FileURL{}, nil
}
func (storedFiles) Open(context.Context, kernel.OwnerID, string) (io.ReadCloser, error) {
	return nil, kernel.NotFound("no bytes")
}
func (storedFiles) RowURLs(_ context.Context, _ kernel.OwnerID, rows [][]media.FileRef) ([]string, error) {
	return make([]string, len(rows)), nil
}
func (storedFiles) PrepareAgentUpload(context.Context, kernel.OwnerID, string, []media.FileRef) (files.UploadResponse, error) {
	return files.UploadResponse{}, nil
}
func (storedFiles) FileUse(context.Context, kernel.OwnerID, string, string) (files.Use, error) {
	return files.Use{Stored: true, Mine: true}, nil
}
func (storedFiles) Reuploaded(context.Context, kernel.OwnerID, string, media.FileRef) (bool, error) {
	return false, nil
}
func (storedFiles) ConfirmAgent(context.Context, kernel.OwnerID, string, []media.FileRef) error {
	return nil
}
func (storedFiles) DropEach(context.Context, []string, func(string, error) bool) error { return nil }

type plainText struct{}

func (plainText) Render(md string) string { return md }

type roleKey struct{}

// syncBarrierStore runs two operations side by side on Postgres. It holds
// both GetThread reads until each completed, then lets Ask's write wait for
// Show's commit, so a stale write would land last. With the row lock the
// plain read is not used and the lock serializes the transactions.
type syncBarrierStore struct {
	library.Store
	both         chan struct{}
	showDone     chan struct{}
	mu           sync.Mutex
	reads        int
	showCloseOne sync.Once
}

func (s *syncBarrierStore) InTx(ctx context.Context, fn func(library.Repo) error) error {
	err := s.Store.InTx(ctx, func(r library.Repo) error { return fn(&syncBarrierRepo{Repo: r, s: s, ctx: ctx}) })
	if err == nil && ctx.Value(roleKey{}) == "show" {
		s.showCloseOne.Do(func() { close(s.showDone) })
	}
	return err
}

type syncBarrierRepo struct {
	library.Repo
	s         *syncBarrierStore
	ctx       context.Context
	plainRead bool
}

func (r *syncBarrierRepo) GetThread(ctx context.Context, owner kernel.OwnerID, id string) (*library.Thread, error) {
	t, err := r.Repo.GetThread(ctx, owner, id)
	if err == nil {
		r.plainRead = true
		r.s.mu.Lock()
		r.s.reads++
		if r.s.reads == 2 {
			close(r.s.both)
		}
		both := r.s.both
		r.s.mu.Unlock()
		<-both
	}
	return t, err
}

func (r *syncBarrierRepo) UpdateThread(ctx context.Context, t *library.Thread) error {
	if r.plainRead && r.ctx.Value(roleKey{}) == "ask" {
		select {
		case <-r.s.showDone:
		case <-r.ctx.Done():
			return r.ctx.Err()
		}
	}
	return r.Repo.UpdateThread(ctx, t)
}

// Concurrent Ask and Show on one thread must not rewind next_seq, which
// would block the next post on the thread's unique (thread_id, seq).
func TestConcurrentAskAndShowKeepNextSeq(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	s, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	t0 := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	must(t, s.Access().CreateMachine(ctx, &accessdomain.Machine{ID: "m_1", Owner: "o_1", Name: "vm", KeyHash: "k_m", CreatedAt: t0, LastSeenAt: t0}))
	must(t, s.Access().CreateAgentSession(ctx, &accessdomain.AgentSession{ID: "s_1", Owner: "o_1", MachineID: "m_1", Agent: "claude-code",
		ExternalID: "x_1", KeyHash: "k_s", CreatedAt: t0, LastUsedAt: t0}))
	store := &syncBarrierStore{Store: s.Library(), both: make(chan struct{}), showDone: make(chan struct{})}
	lib := library.NewService(library.Deps{Store: store, Files: storedFiles{}, Renderer: plainText{},
		Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0)})
	actor := library.Actor{Owner: "o_1", SessionID: "s_1", MachineID: "m_1", Agent: "claude-code", MachineName: "vm"}
	ref := media.FileRef{SHA256: strings.Repeat("a", 64), Size: 3, Type: media.TypePDF, Name: "plan.pdf"}
	must(t, s.Files().SaveFile(ctx, &files.Record{Owner: actor.Owner, SHA256: ref.SHA256, Size: ref.Size, Type: ref.Type, Name: ref.Name, CreatedAt: time.UnixMilli(1)}))
	att := []library.AttachmentInput{{File: &ref}}
	first, err := lib.Show(ctx, actor, library.ShowInput{Title: "first", RetryID: "r1", Attachments: att})
	if err != nil {
		t.Fatal(err)
	}
	showCtx := context.WithValue(ctx, roleKey{}, "show")
	askCtx := context.WithValue(ctx, roleKey{}, "ask")
	var wg sync.WaitGroup
	var showErr, askErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, showErr = lib.Show(showCtx, actor, library.ShowInput{Title: "second", ThreadID: first.ThreadID, RetryID: "r2", Attachments: att})
	}()
	go func() {
		defer wg.Done()
		_, askErr = lib.Ask(askCtx, actor, library.AskInput{ThreadID: first.ThreadID, Text: "question?", RetryID: "q1"})
	}()
	wg.Wait()
	if showErr != nil || askErr != nil {
		t.Fatalf("show %v, ask %v", showErr, askErr)
	}
	if _, err := lib.Show(ctx, actor, library.ShowInput{Title: "third", ThreadID: first.ThreadID, RetryID: "r3", Attachments: att}); err != nil {
		t.Fatalf("the next post after concurrent ask and show: %v", err)
	}
	posts, err := s.Library().ListPosts(ctx, actor.Owner, first.ThreadID)
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 3 || posts[2].Seq != 3 {
		t.Fatalf("posts after concurrency: %+v", posts)
	}
}

// draftBarrierStore forces a save to commit between publication's read of
// the draft and its delete. With the row lock publication holds the draft,
// so the save either changes it first (conflict) or fails after deletion;
// both returning success means the save was silently lost.
type draftBarrierStore struct {
	library.Store
	publishRead   chan struct{}
	saveCommitted chan struct{}
	publishOnce   sync.Once
	saveOnce      sync.Once
}

func (s *draftBarrierStore) InTx(ctx context.Context, fn func(library.Repo) error) error {
	err := s.Store.InTx(ctx, func(r library.Repo) error { return fn(&draftBarrierRepo{Repo: r, s: s, ctx: ctx}) })
	if err == nil && ctx.Value(roleKey{}) == "save" {
		s.saveOnce.Do(func() { close(s.saveCommitted) })
	}
	return err
}

type draftBarrierRepo struct {
	library.Repo
	s   *draftBarrierStore
	ctx context.Context
}

func (r *draftBarrierRepo) GetDraft(ctx context.Context, owner kernel.OwnerID, id string) (*library.Draft, error) {
	d, err := r.Repo.GetDraft(ctx, owner, id)
	if err == nil && r.ctx.Value(roleKey{}) == "publish" {
		r.s.publishOnce.Do(func() { close(r.s.publishRead) })
		select {
		case <-r.s.saveCommitted:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return d, err
}

func (r *draftBarrierRepo) GetDraftForUpdate(ctx context.Context, owner kernel.OwnerID, id string) (*library.Draft, error) {
	d, err := r.Repo.GetDraftForUpdate(ctx, owner, id)
	if err == nil && r.ctx.Value(roleKey{}) == "publish" {
		r.s.publishOnce.Do(func() { close(r.s.publishRead) })
	}
	return d, err
}

func TestConcurrentSaveAndPublishDraftDoesNotLoseSave(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	s, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: "o_1", Role: account.RoleMember, CreatedAt: time.Now()}))
	store := &draftBarrierStore{Store: s.Library(), publishRead: make(chan struct{}), saveCommitted: make(chan struct{})}
	clock := kernel.NewFakeClock(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC))
	lib := library.NewService(library.Deps{Store: store, Files: storedFiles{}, Renderer: plainText{},
		Clock: clock, Publisher: eventlog.NewBus(0)})
	d, err := lib.SaveDraft(ctx, "o_1", library.DraftInput{Title: "v1", Body: "one"})
	if err != nil {
		t.Fatal(err)
	}
	pubCtx := context.WithValue(ctx, roleKey{}, "publish")
	saveCtx := context.WithValue(ctx, roleKey{}, "save")
	var wg sync.WaitGroup
	var pubErr, saveErr error
	var saved library.DraftOutput
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, pubErr = lib.PublishDraft(pubCtx, "o_1", library.PublishDraftInput{ID: d.ID})
	}()
	select {
	case <-store.publishRead:
	case <-time.After(5 * time.Second):
		t.Fatal("publication never reached the draft")
	}
	clock.Advance(time.Second)
	go func() {
		defer wg.Done()
		saved, saveErr = lib.SaveDraft(saveCtx, "o_1", library.DraftInput{ID: d.ID, Title: "v2", Body: "two"})
	}()
	wg.Wait()
	if pubErr != nil && saveErr != nil {
		t.Fatalf("neither went through: publish %v, save %v", pubErr, saveErr)
	}
	if saveErr != nil {
		return // the editor still has the text and says it is not saved
	}
	// Saved after the publish, the text is in a draft of its own.
	kept, err := lib.Draft(ctx, "o_1", saved.ID)
	if err != nil || kept.Body != "two" {
		t.Fatalf("a successful save was lost to the publication: %+v %v", kept, err)
	}
}

// A pruned, empty events table must not make a restored database restart
// event numbering below retained reply cursors.
func TestRestoreKeepsEventSequenceHighWater(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	s, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	const owner = kernel.OwnerID("o_1")
	th := library.NewThread(library.Actor{Owner: owner, SessionID: "s_1", MachineID: "m_1"}, "x", t0)
	must(t, s.Library().CreateThread(ctx, th))
	must(t, s.Library().CreateReply(ctx, &library.Reply{ID: "r_1", Owner: owner, ThreadID: th.ID, SessionID: "s_1",
		Kind: librarydomain.ReplyNote, Seq: 100, CreatedAt: t0}))
	must(t, s.Library().SetCursor(ctx, "s_1", 100))
	_, err = s.p.Write.ExecContext(ctx, `UPDATE mention_clock SET seq = 42 WHERE id = 1`)
	must(t, err)
	dir := t.TempDir()
	v, tables, _, err := Snapshot(ctx, url, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(ctx, url, RestoreInput{Dir: dir, Tables: tables, SchemaVersion: v, Force: true}); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	var seq int64
	must(t, restored.p.Write.QueryRowContext(ctx, `SELECT seq FROM mention_clock WHERE id = 1`).Scan(&seq))
	if seq != 42 {
		t.Fatalf("restored mention clock = %d, want 42", seq)
	}
	e := &eventlogdomain.Event{Owner: owner, Kind: eventlogdomain.EventPostAdded, ThreadID: th.ID, At: t0}
	if err := restored.Library().AppendEvent(ctx, e); err != nil {
		t.Fatal(err)
	}
	if e.Seq <= 100 {
		t.Fatalf("event numbering restarted at %d below retained reply cursor 100", e.Seq)
	}
}
