package editingtest

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Run a second writer at the render boundary, never from inside a transaction.
type renderProbe struct {
	library.Store
	t       *testing.T
	writing bool
	during  func()
}

func (p *renderProbe) InTx(ctx context.Context, fn func(library.Repo) error) error {
	p.writing = true
	defer func() { p.writing = false }()
	return p.Store.InTx(ctx, fn)
}

func (p *renderProbe) Render(body string) string {
	if p.writing {
		p.t.Errorf("rendered %q in the write transaction", body)
	} else if f := p.during; f != nil {
		p.during = nil
		f()
	}
	return testkit.Markdown{}.Render(body)
}

func canvasRender(t *testing.T, d *desk) {
	ctx := t.Context()
	probe := &renderProbe{Store: d.deps.Store, t: t}
	deps := d.deps
	deps.Store, deps.Renderer = probe, probe
	lib := library.NewService(deps)
	var draft library.DraftOutput
	save := func(body string, rev int64) error {
		out, err := lib.SaveDraft(ctx, d.person, library.DraftInput{ID: draft.ID, Revision: &rev, Live: true, Body: body})
		if err == nil {
			draft = out
		}
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	keep := func() (library.PublishOutput, error) {
		return lib.PublishDraft(ctx, d.person, library.PublishDraftInput{ID: draft.ID, Revision: draft.Revision, Keep: true})
	}
	must(save("explicit", 0))
	first, err := keep()
	must(err)
	id := first.ArtifactID
	must(save("read", draft.Revision))
	must(lib.KeepNote(ctx, d.person, id))
	must(save("late", draft.Revision))
	if err := save("older", draft.Revision-1); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("late save: %v", err)
	}
	must(save("resting", draft.Revision))
	d.env.Clock.Advance(library.KeepAfter)
	_, err = lib.KeepResting(ctx)
	must(err)
	must(save("superseded", draft.Revision))
	probe.during = func() { must(save("newer", draft.Revision)) }
	if _, err := keep(); !kernel.Is(err, kernel.KindConflict) {
		t.Errorf("draft changed during render: got %v, want conflict", err)
	}
	probe.during = nil
	latest, err := keep()
	must(err)
	_, editor := d.env.Session(t, d.laptop, "writing")
	d.editor.session = editor.SessionID
	grant := d.allow(t, id)
	post := func(body string) error {
		data, err := json.Marshal(map[string]string{"body": body})
		must(err)
		_, err = lib.Show(ctx, editor, library.ShowInput{Title: "Plan", ThreadID: id, RetryID: body, BaseVersion: latest.Version,
			Attachments: []library.AttachmentInput{{Template: library.NoteTemplate, Data: data}}})
		return err
	}
	probe.during = func() {
		must(save("owner", draft.Revision))
		latest, err = keep()
		must(err)
	}
	if err := post("stale"); !kernel.Is(err, kernel.KindConflict) {
		t.Errorf("version added during render: got %v, want conflict", err)
	}
	// checkBase normally permits this session's own newer versions. But a
	// version that arrived during rendering can change the inherited files.
	probe.during = func() { must(post("concurrent")) }
	if err := post("outdated"); !kernel.Is(err, kernel.KindConflict) {
		t.Errorf("same session advanced during render: got %v, want conflict", err)
	}
	probe.during = func() { d.owner.call(t, "DELETE", "grants/"+grant, nil, nil) }
	if err := post("revoked"); !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("grant removed during render: got %v, want forbidden", err)
	}
	checkRenderedVersions(t, probe.Store, d.person, id)
}

func checkRenderedVersions(t *testing.T, store library.Store, person kernel.OwnerID, id string) {
	posts, err := store.ListPosts(t.Context(), person, id)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"explicit", "read", "late", "resting", "newer", "owner", "concurrent"}
	if len(posts) != len(want) {
		t.Fatalf("got %d versions, want %d", len(posts), len(want))
	}
	for i, p := range posts {
		if html, note := library.ShownHTML(p.SummaryHTML); p.Summary != want[i] || html != "<p>"+want[i]+"</p>" || !note {
			t.Errorf("version %d: %q rendered as %q, want %q as a note's", i+1, p.Summary, p.SummaryHTML, want[i])
		}
	}
}
