package sqlite

import (
	"context"
	"database/sql"
	"os"
	"sync"
)

// openWriterFence holds the database file lock taken by Open before
// migrations run, until ClaimWriter adopts the lock or Close releases it.
// It satisfies sqlstore.WriterFence so the generated Store.Close releases it.
type openWriterFence struct {
	mu   sync.Mutex
	file *os.File
}

func (f *openWriterFence) VerifyTx(context.Context, *sql.Tx) error { return nil }
func (f *openWriterFence) Claim(int32)                             {}
func (f *openWriterFence) Unconfirmed()                            {}

// take hands the held lock to ClaimWriter once.
func (f *openWriterFence) take() func() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	file := f.file
	f.file = nil
	if file == nil {
		return nil
	}
	return file.Close
}

// Close releases the lock if no claim adopted it.
func (f *openWriterFence) Close() error {
	f.mu.Lock()
	file := f.file
	f.file = nil
	f.mu.Unlock()
	if file == nil {
		return nil
	}
	return file.Close()
}
