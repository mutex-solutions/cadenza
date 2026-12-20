package harness

import (
	"context"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// canvasBody is a canvas of a typical length: a heading, a few paragraphs
// and a list, about 1.5 KB of Markdown.
var canvasBody = "# Checkout copy rules\n\n" + strings.Repeat("Keep the promo field under the order total; say what it does in one line.\n", 12) +
	"\n- One step, not two\n- Name the field after what it does\n- No jargon\n"

// artifactActions are the owner's own uploads and canvases (ADR-0002):
// uploading, saving and publishing drafts, renaming, unpublishing and
// deleting. Each write is one transaction; publishing renders Markdown.
//
// Their names start with owner- so they run after the library reads
// (actions run by name): their setups add about a thousand artifacts and
// drafts, and the reads must measure the same library as on main.
func artifactActions() []Action {
	return []Action{
		{Name: "owner-upload", Endpoint: "artifact-upload", Setup: ownerFile, Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/artifacts/uploads", Token: w.owner,
				Body: spec.UploadArtifactInput{Title: fmt.Sprintf("Screenshots %d", i), Files: []media.FileRef{w.file}}}
		}},
		{Name: "owner-draft-save", Endpoint: "draft-save", Setup: drafts, MaxSamples: draftSamples, Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/drafts", Token: w.owner,
				Body: spec.DraftInput{ID: w.queue[0], Title: "Checkout copy rules", Body: canvasBody + fmt.Sprint(i)}}
		}},
		{Name: "owner-draft-publish", Endpoint: "draft-publish", Setup: drafts, MaxSamples: draftSamples, Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/drafts/" + w.queue[i] + "/publish", Token: w.owner}
		}},
		{Name: "owner-draft-discard", Endpoint: "draft-discard", Setup: drafts, MaxSamples: draftSamples, Call: func(w *World, i int) Call {
			return Call{Method: "DELETE", Path: "/api/v1/drafts/" + w.queue[i], Token: w.owner}
		}},
		{Name: "owner-draft", Endpoint: "draft", Setup: drafts, MaxSamples: draftSamples, Call: func(w *World, i int) Call {
			return Call{Method: "GET", Path: "/api/v1/drafts/" + w.queue[i], Token: w.owner}
		}},
		{Name: "owner-drafts", Endpoint: "drafts", Call: func(w *World, _ int) Call {
			return Call{Method: "GET", Path: "/api/v1/drafts", Token: w.owner}
		}},
		{Name: "owner-rename", Endpoint: "artifact-rename", Setup: uploads(false), Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/artifacts/" + w.queue[i] + "/rename", Token: w.owner,
				Body: spec.RenameArtifactInput{Title: fmt.Sprintf("Release notes %d", i)}}
		}},
		{Name: "owner-unpublish", Endpoint: "artifact-unpublish", Setup: uploads(false), Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/artifacts/" + w.queue[i] + "/unpublish", Token: w.owner}
		}},
		{Name: "owner-publish", Endpoint: "artifact-publish", Setup: uploads(true), Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/artifacts/" + w.queue[i] + "/publish", Token: w.owner}
		}},
		{Name: "owner-delete", Endpoint: "artifact-delete", Setup: uploads(false), Call: func(w *World, i int) Call {
			return Call{Method: "DELETE", Path: "/api/v1/artifacts/" + w.queue[i], Token: w.owner}
		}},
	}
}

// ownerFile picks a stored file from the library for the owner's uploads.
func ownerFile(ctx context.Context, w *World, _ int) error {
	for i := 0; i < len(w.m.Threads); i++ {
		var v spec.ThreadView
		if _, err := w.c.Do(ctx, Call{Method: "GET", Path: "/api/v1/threads/" + w.thread(i).ID, Token: w.owner}, &v); err != nil {
			return err
		}
		for _, p := range v.Posts {
			for _, a := range p.Attachments {
				if a.File != nil {
					w.file = *a.File
					return nil
				}
			}
		}
	}
	return fmt.Errorf("no thread in the library holds a file")
}

// draftSamples is how many calls the draft actions time: their setup
// keeps a draft per call (and a few warm-up calls), which must fit under
// the cap of spec.MaxDrafts per owner.
const draftSamples = spec.MaxDrafts - 50

// drafts discards the drafts earlier actions left, then saves n new canvas
// drafts and queues them.
func drafts(ctx context.Context, w *World, n int) error {
	var left spec.DraftList
	if _, err := w.c.Do(ctx, Call{Method: "GET", Path: "/api/v1/drafts", Token: w.owner}, &left); err != nil {
		return err
	}
	for _, d := range left.Drafts {
		if _, err := w.c.Do(ctx, Call{Method: "DELETE", Path: "/api/v1/drafts/" + d.ID, Token: w.owner}, nil); err != nil {
			return err
		}
	}
	w.queue = w.queue[:0]
	for i := range n {
		var out spec.DraftOutput
		in := spec.DraftInput{Title: fmt.Sprintf("Copy rules %d", i), Body: canvasBody}
		if _, err := w.c.Do(ctx, Call{Method: "POST", Path: "/api/v1/drafts", Token: w.owner, Body: in}, &out); err != nil {
			return err
		}
		w.queue = append(w.queue, out.ID)
	}
	return nil
}

// uploads makes n of the owner's uploads and queues them, taken back
// (unpublished) when the action publishes them again.
func uploads(unpublished bool) func(ctx context.Context, w *World, n int) error {
	return func(ctx context.Context, w *World, n int) error {
		if err := ownerFile(ctx, w, n); err != nil {
			return err
		}
		w.queue = w.queue[:0]
		for i := range n {
			var out spec.PublishOutput
			in := spec.UploadArtifactInput{Title: fmt.Sprintf("Mockups %d", i), Files: []media.FileRef{w.file}}
			if _, err := w.c.Do(ctx, Call{Method: "POST", Path: "/api/v1/artifacts/uploads", Token: w.owner, Body: in}, &out); err != nil {
				return err
			}
			if unpublished {
				call := Call{Method: "POST", Path: "/api/v1/artifacts/" + out.ArtifactID + "/unpublish", Token: w.owner}
				if _, err := w.c.Do(ctx, call, nil); err != nil {
					return err
				}
			}
			w.queue = append(w.queue, out.ArtifactID)
		}
		return nil
	}
}
