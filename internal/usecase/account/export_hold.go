package account

import (
	"context"
	"io"
	"log/slog"
	"os"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// heldWriter keeps what is written to it in a temporary file until release.
// An export reads its rows into one: a client may take its download slowly,
// and a database read that stays open for it keeps SQLite's log growing.
type heldWriter struct {
	to  io.Writer
	tmp *os.File // nil once released
}

// hold returns a writer that holds back what goes to w. Where no temporary
// file can be made it holds nothing back.
func hold(ctx context.Context, w io.Writer, log *slog.Logger) *heldWriter {
	tmp, err := os.CreateTemp("", "cadenza-export-*.zip")
	if err != nil {
		log.WarnContext(ctx, "no temporary file for an export: the database is read as slowly as the client reads", "error", err)
		return &heldWriter{to: w}
	}
	// Without its name nothing is left when the server is killed. Where an open
	// file can't be removed, drop does it.
	_ = os.Remove(tmp.Name())
	return &heldWriter{to: w, tmp: tmp}
}

func (h *heldWriter) Write(b []byte) (int, error) {
	if h.tmp == nil {
		return h.to.Write(b)
	}
	n, err := h.tmp.Write(b)
	if err != nil {
		return n, noRoomToExport(err)
	}
	return n, nil
}

// release passes on what was held back; later writes go straight through.
func (h *heldWriter) release() error {
	if h.tmp == nil {
		return nil
	}
	defer h.drop()
	if _, err := h.tmp.Seek(0, io.SeekStart); err != nil {
		return noRoomToExport(err)
	}
	if _, err := io.Copy(h.to, h.tmp); err != nil {
		return kernel.Internal(err, "write export")
	}
	return nil
}

// drop lets go of the temporary file.
func (h *heldWriter) drop() {
	if h.tmp == nil {
		return
	}
	_ = h.tmp.Close()
	_ = os.Remove(h.tmp.Name())
	h.tmp = nil
}

func noRoomToExport(err error) error {
	e := kernel.Unavailable("the temporary file for the export failed").
		WithFix("check that the server's temporary directory (TMPDIR) has free space, then export again")
	e.Err = err
	return e
}
