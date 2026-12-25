package e2e

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The first start after the upgrade answers at once: titles are found and the
// search says that text is still to come, until the running server has read it.
func TestOlderArtifactsAreReadWhileTheServerRuns(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	s.file("plan.md", []byte("The lighthouse stays lit."))
	s.mustCadenza("post", "plan.md", "--title", "Harbour plan")
	search := func(q string) spec.LibraryPage {
		t.Helper()
		var page spec.LibraryPage
		s.api("GET", "/api/v1/library?q="+q, nil, &page)
		return page
	}
	if p := search("lighthouse"); len(p.Items) != 1 || p.StillReading {
		t.Fatalf("a new artifact is found at once: %+v", p)
	}
	s.stop()

	forgetSearch(t, filepath.Join(s.cfg.DataDir, "cadenza.db"))
	cfg := s.cfg
	cfg.Addr = "127.0.0.1:0"
	next, err := app.New(context.Background(), cfg, "e2e", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	ts := httptest.NewServer(next.Handler())
	defer ts.Close()
	s.url = ts.URL
	if p := search("lighthouse"); len(p.Items) != 0 || !p.StillReading {
		t.Fatalf("before it is read: %+v", p)
	}
	if p := search("harbour"); len(p.Items) != 1 || !p.StillReading {
		t.Fatalf("the title before it is read: %+v", p)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- next.Run(ctx) }()
	deadline := time.After(time.Minute)
	for search("lighthouse").StillReading {
		select {
		case err := <-done:
			t.Fatalf("Run ended: %v", err)
		case <-deadline:
			t.Fatal("the artifact was not read")
		case <-time.After(time.Millisecond):
		}
	}
	if p := search("lighthouse"); len(p.Items) != 1 {
		t.Fatalf("after it is read: %+v", p)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// forgetSearch leaves the database as the upgrade does: nothing is read.
func forgetSearch(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`DELETE FROM search_read; DELETE FROM search_parts; INSERT INTO threads_search (threads_search) VALUES ('delete-all');
INSERT INTO threads_search (rowid, words) SELECT doc, words FROM search_docs`); err != nil {
		t.Fatal(err)
	}
}
