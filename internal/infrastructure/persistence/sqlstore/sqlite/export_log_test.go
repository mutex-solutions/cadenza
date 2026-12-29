package sqlite

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// noFiles is the storage of a server without files.
type noFiles struct{ account.Blobs }

// firstWrite calls fn when an export's client is given its first bytes.
type firstWrite struct{ fn func() }

func (w *firstWrite) Write(b []byte) (int, error) {
	if w.fn != nil {
		w.fn()
		w.fn = nil
	}
	return io.Discard.Write(b)
}

// The log starts over while a client is still taking its export, however long
// it takes for that.
func TestTheLogRestartsWhileAClientTakesItsExport(t *testing.T) {
	s, path := openFile(t)
	ctx, now := context.Background(), kernel.SystemClock{}.Now()
	owner := kernel.OwnerID("o_1")
	if err := s.Account().CreateAccount(ctx, &account.Account{ID: owner, Email: "ana@example.com", Role: account.RoleMember, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	for range 200 { // titles that don't compress, so the ZIP is written while they are read
		b := make([]byte, 60)
		_, _ = rand.Read(b)
		th, err := library.NewOwnerArtifact(owner, librarydomain.KindCanvas, hex.EncodeToString(b), now)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Library().CreateThread(ctx, th); err != nil {
			t.Fatal(err)
		}
	}
	cp := newTestCheckpointer(t, s, path, 10)
	restarted := false
	accounts := account.NewService(account.Deps{Store: s.Account(), Archive: s.Archive(), Blobs: noFiles{}, Clock: kernel.SystemClock{}})
	err := accounts.Export(ctx, owner, &firstWrite{func() {
		fill(t, s, "during", 50) //nolint:contextcheck // it has a context of its own
		var err error
		if restarted, err = cp.restart(ctx, time.Now().Add(restartWait)); err != nil {
			t.Error(err)
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !restarted {
		t.Fatal("the export kept the log from starting over")
	}
}
