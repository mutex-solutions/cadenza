package httpapi_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestSharedReadKeepsVersionBase(t *testing.T) {
	w := newOwnersArtifact(t)
	key, _ := w.Session(t, w.machineOf(t, w.eve, "home"), "reader")
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: 4}, nil)
	path := "/api/v1/artifacts/" + w.page
	other, _ := w.Session(t, w.machineOf(t, w.eve, "work"), "reader")
	for _, token := range []string{key, other, key} {
		w.mustCall(t, "GET", path+"?originals=true", token, nil, nil)
	}
	ref := media.FileRef{SHA256: w.file, Size: 6, Type: media.TypePNG, Name: "a.png"}
	w.mustCall(t, "POST", "/api/v1/posts", w.agentKey, spec.ShowInput{ThreadID: w.page, Title: "next", BaseVersion: 1, RetryID: "next", Attachments: []spec.Attachment{{File: &ref}}}, nil)
	for _, token := range []string{w.agentKey, key} {
		var out spec.ArtifactContent
		w.mustCall(t, "GET", "/api/v1/artifacts/"+w.page+"?originals=true", token, nil, &out)
		if len(out.Posts) != 2 || out.Posts[1].BaseVersion != 1 {
			t.Fatalf("shared by %q: expected two posts, second based on v1; got %+v", out.Artifact.SharedBy, out.Posts)
		}
	}
	var trace spec.Trace
	w.mustCall(t, "GET", path+"/trace", w.ownerToken, nil, &trace)
	opens := map[int]int{}
	for _, l := range trace.Lines {
		if l.Action == "opened" {
			opens[l.Version]++
		}
	}
	if len(opens) != 2 || opens[1] != 2 || opens[2] != 1 {
		t.Fatalf("opens by version: %v", opens)
	}
}

// Publish and reopen access between an unlocked read and its permission check.
// Inside a transaction, the artifact lock excludes this change.
type versionRead struct {
	library.Store
	after func()
}

func (s versionRead) ListPosts(ctx context.Context, o kernel.OwnerID, id string) ([]library.Post, error) {
	p, err := s.Store.ListPosts(ctx, o, id)
	s.after()
	return p, err
}

func TestSharedFileUsesVersionAtRecheck(t *testing.T) {
	w := newOwnersArtifact(t)
	_, a := w.Session(t, w.machineOf(t, w.eve, "home"), "reader")
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: 4}, nil)
	ctx := t.Context()
	x, err := w.Library.Resolve(ctx, library.Caller{Account: w.eve, SessionID: a.SessionID}, w.note, spec.RoleView)
	if err != nil {
		t.Fatal(err)
	}
	set := func(on bool) {
		w.mustCall(t, "POST", "/api/v1/shared-artifacts/"+w.note+"/agents", w.eveToken, spec.MemberAgentsInput{On: on}, nil)
	}
	set(false)
	store := versionRead{w.Store.Library(), func() {
		w.mustCall(t, "POST", "/api/v1/drafts/"+w.ids["the draft"]+"/publish", w.ownerToken, nil, nil)
		set(true)
	}}
	lib := library.NewService(library.Deps{Store: store, Files: w.Files, Clock: w.Clock})
	_, err = lib.SharedFile(ctx, x, sha("pixels of Trip"), "")
	if !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("v1 while off, only v2 when on; expected not found, got %v", err)
	}
}

func TestMemberAgentDoesNotKeepALiveDraft(t *testing.T) {
	w := newOwnersArtifact(t)
	id, _ := w.sharedNote(t, w.ownerToken, "Live")
	w.place(t, w.owner, id, w.eve, librarydomain.RoleView, librarydomain.ShareIn)
	key, _ := w.Session(t, w.machineOf(t, w.eve, "home"), "reader")
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: 4}, nil)
	w.mustCall(t, "POST", "/api/v1/drafts", w.ownerToken, spec.DraftInput{ArtifactID: id, Title: "Live", Body: "still typing", Live: true, BaseVersion: 1}, nil)
	var got spec.ArtifactContent
	w.mustCall(t, "GET", "/api/v1/artifacts/"+id+"?originals=true", key, nil, &got)
	if got.Version != 1 {
		t.Fatalf("member read made version %d", got.Version)
	}
}
