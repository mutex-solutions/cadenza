package publicpage

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func keptCopy(id string, version int) *sharing.Copy {
	return &sharing.Copy{ID: id, StoredDigest: sha256.Sum256(fmt.Append(nil, version)), Content: sharing.CopyContent{Title: "T", Version: version}, UpdatedAt: time.UnixMilli(int64(version))}
}

func keptText(t *testing.T, p *keptPage, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	if err := p.writeTo(&b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// Visitors who come at the same time share one drawing, and so do later ones
// until the page has a new version.
func TestAPageIsDrawnOnceAVersion(t *testing.T) {
	k := newKeptPages(maxKept)
	var drawn atomic.Int32
	started, finish := make(chan struct{}), make(chan struct{})
	first := func() view {
		drawn.Add(1)
		close(started)
		<-finish
		return view{Copy: keptCopy("c_1", 1), Summary: "one"}
	}
	again := func() view {
		drawn.Add(1)
		return view{Copy: keptCopy("c_1", 2), Summary: "two"}
	}
	var visitors sync.WaitGroup
	visit := func(draw func() view) {
		visitors.Go(func() {
			p, err := k.page(keptCopy("c_1", 1), "/p/x", draw)
			if err != nil || !strings.Contains(keptText(t, p, nil), "one") {
				t.Errorf("a visitor got another page: %v", err)
			}
		})
	}
	visit(first)
	<-started
	for range 20 {
		visit(again)
	}
	close(finish)
	visitors.Wait()
	if n := drawn.Load(); n != 1 {
		t.Fatalf("21 visitors: drawn %d times", n)
	}
	p, err := k.page(keptCopy("c_1", 2), "/p/x", again)
	if got := keptText(t, p, err); !strings.Contains(got, "two") || drawn.Load() != 2 || len(k.pages) != 1 {
		t.Fatalf("a new version: drawn %d times, %d kept: %s", drawn.Load(), len(k.pages), got)
	}
}

// What is kept has a bound: the page opened longest ago goes first, and one
// larger than all the room is drawn but not kept.
func TestKeptPagesHaveABound(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // text that doesn't compress
	text := func(n int) markup {
		b := make([]byte, n)
		for i := range b {
			b[i] = "abcdefghijklmnopqrstuvwxyz"[random.IntN(26)]
		}
		return markup(b)
	}
	k := newKeptPages(14_000)
	open := func(id string, size int) (drawn bool) {
		p, err := k.page(keptCopy(id, 1), "/p/"+id, func() view {
			drawn = true
			return view{Copy: keptCopy(id, 1), Summary: text(size)}
		})
		if got := keptText(t, p, err); len(got) < size {
			t.Fatalf("%s: %d bytes of %d", id, len(got), size)
		}
		sum := 0
		for _, p := range k.pages {
			sum += p.size
		}
		if k.size != sum || sum > k.most {
			t.Fatalf("after %s: %d bytes kept, counted as %d", id, sum, k.size)
		}
		return drawn
	}
	for i, c := range []struct {
		id    string
		size  int
		drawn bool
	}{{"a", 8000, true}, {"b", 8000, true}, {"a", 8000, false}, {"c", 8000, true}, {"a", 8000, false}, {"b", 8000, true},
		{"large", 80_000, true}, {"large", 80_000, true}, {"b", 8000, false}} {
		if got := open(c.id, c.size); got != c.drawn {
			t.Errorf("visit %d, of %s: drawn %v, want %v", i+1, c.id, got, c.drawn)
		}
	}
}

// A drawing that fails holds nobody up: whoever waited draws for themselves.
func TestAFailedDrawingHoldsNobodyUp(t *testing.T) {
	k := newKeptPages(maxKept)
	func() {
		defer func() { _ = recover() }()
		_, _ = k.page(keptCopy("c_1", 1), "/p/x", func() view { panic("no") })
	}()
	if len(k.pages) != 0 {
		t.Fatal("kept a page that wasn't drawn")
	}
	p, err := k.page(keptCopy("c_1", 1), "/p/x", func() view { return view{Copy: keptCopy("c_1", 1), Summary: "one"} })
	if got := keptText(t, p, err); !strings.Contains(got, "one") {
		t.Fatal(got)
	}
}

// A public page is drawn for its first visitor. Another one gets the same
// page, with their own way to the app, until it changes, is closed or removed.
func TestVisitorsShareADrawnPublicPage(t *testing.T) {
	e := testkit.New(t)
	ana, _ := e.Public(t)
	out, err := e.Sharing.AddHostKey(t.Context(), ana, "Home")
	noError(t, err)
	key, err := e.Sharing.AuthenticateHostKey(t.Context(), out.Key)
	noError(t, err)
	in := func(version int) sharing.IncomingCopy {
		view := fmt.Sprintf(`{"template":"t","slots":[{"name":"x","block":"list","label":"X","value":["words %d","more"]}]}`, version)
		return sharing.IncomingCopy{Audience: sharingdomain.AudiencePublic, Content: sharing.CopyContent{Title: "T", Kind: "post", Version: version,
			Post: library.PostView{Attachments: []library.AttachmentView{{Template: "t", Data: json.RawMessage(view)}}}}}
	}
	sent, err := e.Sharing.Receive(t.Context(), key, in(1))
	noError(t, err)
	_, slug, _ := strings.Cut(sent.Link, "/p/")
	pages := New(Deps{Sharing: e.Sharing, Access: e.Access, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), PublicURL: "https://cadenza.test"})
	see := func(agent string, status int, want string) string {
		t.Helper()
		r := httptest.NewRequest("GET", "https://cadenza.test/p/"+slug, nil)
		r.Header.Set("User-Agent", agent)
		w := httptest.NewRecorder()
		pages.ServeHTTP(w, r)
		if body := w.Body.String(); w.Code != status || !strings.Contains(body, want) || !strings.HasSuffix(body, "</html>\n") {
			t.Fatalf("%d, want %d and %q: %s", w.Code, status, want, body)
		}
		return w.Body.String()
	}
	first := see("", http.StatusOK, "<p>words 1</p>")
	drawn := pages.kept.pages[sent.ID]
	if see("", http.StatusOK, "") != first {
		t.Error("the second visitor got another page")
	}
	if phone := see("iPhone", http.StatusOK, "Open in Cadenza"); !strings.Contains(phone, "<p>words 1</p>") {
		t.Errorf("a phone's page: %s", phone)
	}
	if drawn == nil || pages.kept.pages[sent.ID] != drawn {
		t.Error("the page was drawn again")
	}
	changed := in(2)
	changed.Content.Version = 1 // same millisecond and version, different words
	_, err = e.Sharing.ReceiveUpdate(t.Context(), key, sent.ID, changed)
	noError(t, err)
	if body := see("", http.StatusOK, ""); strings.Contains(body, "words 1") || !strings.Contains(body, "words 2") {
		t.Error("same version still has old text")
	}
	_, err = e.Sharing.ReceiveUpdate(t.Context(), key, sent.ID, in(2))
	noError(t, err)
	if strings.Contains(see("", http.StatusOK, "<p>words 2</p>"), "words 1") {
		t.Error("the page still shows what was replaced")
	}
	_, err = e.Sharing.ReceiveSet(t.Context(), key, sent.ID, sharing.IncomingCopySet{On: new(false)})
	noError(t, err)
	see("", http.StatusForbidden, "This page is closed")
	noError(t, e.Sharing.ReceiveRemove(t.Context(), key, sent.ID))
	see("", http.StatusNotFound, "Nothing here")
}

func noError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
