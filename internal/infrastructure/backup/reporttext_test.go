package backup_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// Reports that share a page's text have it after a backup and a restore, those
// from before the text was shared too, and a new one still finds it.
func TestReportedTextComesBack(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			at := time.UnixMilli(9).UTC()
			shown := legal.Shown{Title: "Page", Summary: "Chữ của trang", Version: 4, At: at}
			add := func(st stores, id string) {
				t.Helper()
				r := &legal.Report{ID: id, Reason: legal.ReasonOther, Path: "/p/abc", Name: "A", Email: "a@example.com", Details: "d",
					Status: legal.ReportReceived, CreatedAt: at, Shown: shown}
				if err := st.Legal().CreateReport(ctx, r); err != nil {
					t.Fatal(err)
				}
			}
			from, to := eng.fresh(t), eng.fresh(t)
			changeAt(t, eng, from, 89, `INSERT INTO reports (id, reason, path, name, email, details, status, created_at, shown_title, shown_summary, shown_version, shown_at)
				VALUES ('rp_old', 'other', '/p/abc', 'A', 'a@example.com', 'd', 'received', 1, 'Page', 'Chữ của trang', 4, 9)`)
			st := eng.open(t, from)
			add(st, "rp_new")
			if err := st.Close(); err != nil {
				t.Fatal(err)
			}
			archive := filepath.Join(t.TempDir(), "backup.tar.gz")
			if _, err := backup.Create(ctx, from, archive, "0.3.23"); err != nil {
				t.Fatal(err)
			}
			if _, err := backup.Restore(ctx, to, archive, false); err != nil {
				t.Fatal(err)
			}
			st = eng.open(t, to)
			defer st.Close()
			add(st, "rp_later")
			for _, id := range []string{"rp_old", "rp_new", "rp_later"} {
				if r, err := st.Legal().GetReport(ctx, id); err != nil || r.Shown != shown {
					t.Errorf("%s shows %+v, %v; want %+v", id, r, err, shown)
				}
			}
			var texts int
			if err := eng.raw(t, to).QueryRow(`SELECT COUNT(*) FROM reports WHERE shown_summary <> ''`).Scan(&texts); err != nil || texts != 1 {
				t.Errorf("%d reports keep the text, %v; want 1", texts, err)
			}
		})
	}
}
