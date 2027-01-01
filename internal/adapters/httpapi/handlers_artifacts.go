package httpapi

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// artifactHandlers serve the owner's uploads and canvases: uploading,
// drafts and publishing, renaming, unpublishing and deleting.
func (a *API) artifactHandlers() map[string]handler {
	return map[string]handler{
		"drawing-new": a.newDrawing, "draw": a.draw,
		"artifact-upload": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.UploadArtifactInput
			if err := decode(r, &in); err != nil {
				return err
			}
			up := specmap.UploadArtifactInputFromSpec(in)
			up.ClientID, up.ClientName = p.Client()
			return created(w)(specmap.Result(specmap.PublishOutputToSpec)(a.d.Library.Upload(r.Context(), p.Owner, up)))
		},
		"drafts": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.DraftListToSpec)(a.d.Library.FindDrafts(r.Context(), p.Owner, r.URL.Query().Get("q"))))
		},
		"draft": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.DraftToSpec)(a.d.Library.Draft(r.Context(), p.Owner, r.PathValue("id"))))
		},
		"draft-save": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.DraftInput
			if err := decode(r, &in); err != nil {
				return err
			}
			draft := specmap.DraftInputFromSpec(in)
			draft.ClientID, draft.ClientName = p.Client()
			return respond(w)(specmap.Result(specmap.DraftOutputToSpec)(a.d.Library.SaveDraft(r.Context(), p.Owner, draft)))
		},
		"draft-discard": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			revision, err := queryNumber(r.URL.Query(), "revision")
			if err != nil {
				return err
			}
			artifactID, err := a.d.Library.DiscardDraft(r.Context(), p.Owner, r.PathValue("id"), revision)
			return respond(w)(spec.DiscardDraftOutput{ArtifactID: &artifactID}, err)
		},
		"draft-publish": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			in, err := publishDraftInput(r)
			if err != nil {
				return err
			}
			in.ClientID, _ = p.Client()
			return created(w)(specmap.Result(specmap.PublishOutputToSpec)(a.d.Library.PublishDraft(r.Context(), p.Owner, in)))
		},
		"artifact-rename": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.RenameArtifactInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Library.Rename(r.Context(), p.Owner, r.PathValue("id"), in.Title))
		},
		"artifact-unpublish": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.UnpublishInput
			if err := decodeOptional(r, &in); err != nil { // apps before v0.3.14 send nothing
				return err
			}
			return respond(w)(specmap.Result(specmap.UnpublishOutputToSpec)(a.d.Sharing.Unpublish(r.Context(), p.Owner, r.PathValue("id"), in.KeepPages)))
		},
		"artifact-publish": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.PublishAgainInput
			if err := decodeOptional(r, &in); err != nil { // apps before v0.3.14 send nothing
				return err
			}
			off, err := a.d.Sharing.Republish(r.Context(), p.Owner, r.PathValue("id"), in.Open)
			return respond(w)(spec.PublishAgainOutput{PagesOff: off.Pages, LinksOff: off.Links}, err)
		},
		"artifact-delete": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(spec.DeleteArtifactOutput{RestoreDays: spec.DeleteGraceDays}, a.d.Library.Delete(r.Context(), p.Owner, r.PathValue("id")))
		},
		"artifact-delete-copies": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			n, err := a.d.Sharing.DeleteWithCopies(r.Context(), p.Owner, r.PathValue("id"))
			return respond(w)(spec.DeleteArtifactOutput{RestoreDays: spec.DeleteGraceDays, CopiesRemoved: n}, err)
		},
		"artifact-restore": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Library.Restore(r.Context(), p.Owner, r.PathValue("id")))
		},
		"pictures-set": a.setPictures,
	}
}

// setPictures saves whether the account keeps new PNG pictures sharp.
func (a *API) setPictures(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.Pictures
	if err := decode(r, &in); err != nil {
		return err
	}
	return respond(w)(in, a.d.Files.SetKeepSharp(r.Context(), p.Owner, in.KeepSharp))
}

// publishDraftInput reads the draft and spec.PublishDraftQuery of a publish.
func publishDraftInput(r *http.Request) (library.PublishDraftInput, error) {
	q := r.URL.Query()
	revision, err := queryNumber(q, "revision")
	if err != nil {
		return library.PublishDraftInput{}, err
	}
	base, err := queryNumber(q, "base_version")
	if err != nil {
		return library.PublishDraftInput{}, err
	}
	writtenOn, err := queryNumber(q, "written_on")
	// Sent without a value it is a mistake: taken as false, the draft would go.
	keep, sent := q.Get("keep"), q.Has("keep")
	if err == nil && sent && keep != "true" && keep != "false" {
		err = kernel.Invalid("keep is true or false, got %q", keep)
	}
	return library.PublishDraftInput{ID: r.PathValue("id"), Revision: revision, BaseVersion: int(base), WrittenOn: int(writtenOn), Keep: keep == "true"}, err
}

// queryNumber is a whole number in the query, 0 for none.
func queryNumber(q url.Values, name string) (int64, error) {
	v := q.Get(name)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, kernel.Invalid("%s must be a whole number", name).WithFix("send the number the server gave you, or leave %s out", name)
	}
	return n, nil
}
