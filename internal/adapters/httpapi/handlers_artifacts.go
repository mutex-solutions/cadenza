package httpapi

import (
	"net/http"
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
			return respond(w)(specmap.Result(specmap.DraftListToSpec)(a.d.Library.Drafts(r.Context(), p.Owner)))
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
			revision, err := queryNumber(r, "revision")
			if err != nil {
				return err
			}
			return done(w, a.d.Library.DiscardDraft(r.Context(), p.Owner, r.PathValue("id"), revision))
		},
		"draft-publish": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			in, err := publishDraftInput(r)
			if err != nil {
				return err
			}
			in.ClientID, _ = p.Client()
			return created(w)(specmap.Result(specmap.PublishOutputToSpec)(a.d.Library.PublishDraft(r.Context(), p.Owner, in)))
		},
		"artifact-put-back": a.putBack,
		"artifact-rename": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.RenameArtifactInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Library.Rename(r.Context(), p.Owner, r.PathValue("id"), in.Title))
		},
		"artifact-unpublish": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Library.SetPublished(r.Context(), p.Owner, r.PathValue("id"), false))
		},
		"artifact-publish": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Library.SetPublished(r.Context(), p.Owner, r.PathValue("id"), true))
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
		"retention": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.RetentionToSpec)(a.d.Library.Retention(r.Context(), p.Owner)))
		},
		"retention-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.RetentionInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.RetentionToSpec)(a.d.Library.SetRetention(r.Context(), p.Owner, in.ArchivedDays)))
		},
		"pictures-set": a.setPictures,
	}
}

func (a *API) putBack(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.PutBackInput
	if err := decode(r, &in); err != nil {
		return err
	}
	out, err := a.d.Library.PutBack(r.Context(), p.Owner, r.PathValue("id"), library.PutBackInput(in))
	return created(w)(specmap.PublishOutputToSpec(out), err)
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
	revision, err := queryNumber(r, "revision")
	if err != nil {
		return library.PublishDraftInput{}, err
	}
	base, err := queryNumber(r, "base_version")
	return library.PublishDraftInput{ID: r.PathValue("id"), Revision: revision, BaseVersion: int(base)}, err
}

// queryNumber is a whole number in the query, 0 for none.
func queryNumber(r *http.Request, name string) (int64, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, kernel.Invalid("%s must be a whole number", name).WithFix("send the number the server gave you, or leave %s out", name)
	}
	return n, nil
}
