package httpapi_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// kindsAfter are the kinds of a person's events about an artifact, "" for any,
// after a number, and the last number.
func (h *harness) kindsAfter(t *testing.T, token, artifact string, after int64) (kinds string, last int64) {
	t.Helper()
	var out spec.EventList
	h.mustCall(t, "GET", "/api/v1/events?after="+strconv.FormatInt(after, 10), token, nil, &out)
	var all []string
	for _, e := range out.Events {
		// A refresh names the artifact by ref alone; only joining sets both fields.
		if artifact == "" || e.ThreadID == artifact || (e.Kind == spec.EventSharedChanged && e.RefID == artifact) {
			all = append(all, e.Kind)
		}
	}
	return strings.Join(all, " "), max(out.Last, after)
}

// Eve's events say that something she may see changed. What the owner does
// with agents' access, drafts, stars, copies and computers is not among them,
// and no row names a session or a computer.
func TestAnInvitedPersonsEvents(t *testing.T) {
	w := newOwnersArtifact(t)
	_, from := w.kindsAfter(t, w.eveToken, "", 0)
	do := func(what, want string, act func() error) {
		t.Helper()
		if err := act(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		got, last := w.kindsAfter(t, w.eveToken, "", from)
		from = last
		if got != want {
			t.Errorf("%s: Eve is told %q, want %q", what, got, want)
		}
	}
	ctx := t.Context()
	do("a comment", spec.EventReplyAdded, func() error {
		_, err := w.Library.AddReply(ctx, w.owner, library.ReplyInput{PostID: w.post, Kind: spec.ReplyNote, Text: "again"})
		return err
	})
	do("a new name", spec.EventArtifactRenamed, func() error { return w.Library.Rename(ctx, w.owner, w.note, "Trip 2") })
	do("a star", "", func() error { return w.Library.Star(ctx, w.owner, w.page) })
	do("hidden from agents", "", func() error { return w.Library.SetPublished(ctx, w.owner, w.note, false) })
	do("shown to agents", "", func() error { return w.Library.SetPublished(ctx, w.owner, w.note, true) })
	do("another draft", "", func() error {
		w.mustCall(t, "POST", "/api/v1/drafts", w.ownerToken, spec.DraftInput{ArtifactID: w.note, Title: "Trip", Body: "more"}, nil)
		return nil
	})
	do("deleted", spec.EventSharedChanged, func() error { return w.Library.Delete(ctx, w.owner, w.page) })
	do("back", "", func() error { return w.Library.Restore(ctx, w.owner, w.page) })

	all := w.answer(t, "GET", "/api/v1/events?after=1", w.eveToken)
	for _, kind := range []string{"the draft", "the copy", "the session", "the machine"} {
		if strings.Contains(all, w.ids[kind]) {
			t.Errorf("Eve's events name %s: %s", kind, all)
		}
	}
	for _, kind := range []string{"access.", "machine.", "draft.", "star.", "copy.", "device."} {
		if strings.Contains(all, `"kind":"`+kind) {
			t.Errorf("Eve is told of %s: %s", kind, all)
		}
	}
}

// A block has the other person's apps look again, without saying why, and
// nothing about the artifact reaches them after it.
func TestABlockedPersonsEventsEnd(t *testing.T) {
	w := newOwnersArtifact(t)
	_, from := w.kindsAfter(t, w.eveToken, w.note, 0)
	if err := w.Sharing.Block(t.Context(), w.owner, string(w.eve), true); err != nil {
		t.Fatal(err)
	}
	if err := w.Library.Rename(t.Context(), w.owner, w.note, "Trip B"); err != nil {
		t.Fatal(err)
	}
	if got, _ := w.kindsAfter(t, w.eveToken, w.note, from); got != spec.EventSharedChanged {
		t.Errorf("after a block Eve is told %q", got)
	}
}

// Somebody invited who did not accept hears nothing of the artifact.
func TestWhoDidNotAcceptGetsNoEvents(t *testing.T) {
	w := newOwnersArtifact(t)
	for _, state := range []string{librarydomain.ShareInvited, librarydomain.ShareDeclined, librarydomain.ShareLeft, librarydomain.ShareRemoved} {
		w.place(t, w.owner, w.note, w.eve, librarydomain.RoleEdit, state)
		_, from := w.kindsAfter(t, w.eveToken, w.note, 0)
		if err := w.Library.Rename(t.Context(), w.owner, w.note, "Trip "+state); err != nil {
			t.Fatal(err)
		}
		if got, _ := w.kindsAfter(t, w.eveToken, w.note, from); got != "" {
			t.Errorf("%s: told %q", state, got)
		}
	}
}
