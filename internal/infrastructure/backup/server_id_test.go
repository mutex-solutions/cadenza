package backup_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
)

// A restored server is the one the backup was made of, so the apps keep what
// they have for it; a server on an empty database is another one.
func TestARestoredServerKeepsItsID(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			src, dst := eng.fresh(t), eng.fresh(t)
			st := eng.open(t, src).(settingsStore)
			id, err := infrastructure.ServerID(ctx, st.Settings())
			out := filepath.Join(t.TempDir(), "cadenza.backup.tar.gz")
			_, cerr := backup.Create(ctx, src, out, "0.9.0")
			if err := errors.Join(err, cerr, st.Close()); err != nil {
				t.Fatal(err)
			}
			if _, err := backup.Restore(ctx, dst, out, false); err != nil {
				t.Fatal(err)
			}
			restored := eng.open(t, dst).(settingsStore)
			defer restored.Close()
			if got, err := infrastructure.ServerID(ctx, restored.Settings()); err != nil || got != id || id == "" {
				t.Errorf("restored: %q, want %q (%v)", got, id, err)
			}
		})
	}
}
