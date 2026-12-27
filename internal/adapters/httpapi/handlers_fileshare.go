package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// fileShareHandlers serve .cadenza files: export an artifact,
// open an uploaded file.
func (a *API) fileShareHandlers() map[string]handler {
	return map[string]handler{
		"artifact-export": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ExportFileInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return created(w)(specmap.Result(specmap.ExportFileOutputToSpec)(a.d.FileShare.Export(r.Context(), p.Owner, r.PathValue("id"), specmap.ExportFileInputFromSpec(in))))
		},
		"artifact-file-open": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.OpenFileInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.OpenFileOutputToSpec)(a.d.FileShare.Open(r.Context(), p.Owner, specmap.OpenFileInputFromSpec(in))))
		},
	}
}

// threadView is one artifact with everything in it and, when it was opened
// from a .cadenza file, where it came from.
func (a *API) threadView(w http.ResponseWriter, r *http.Request, x library.Reach) error {
	out, err := a.d.Library.OpenShared(r.Context(), x)
	if err != nil {
		return err
	}
	if x.Owned() {
		if out.Origin, err = a.d.FileShare.Origin(r.Context(), x.Owner(), out.Thread.ID); err != nil {
			return err
		}
	}
	view, err := a.viewWithAuthors(r, x, out)
	if err != nil {
		return err
	}
	switch part := r.URL.Query().Get("view"); part {
	case "summary", "latest":
		posts := []spec.PostView{}
		if part == "latest" {
			for i, p := range view.Posts {
				if len(posts) == 0 || p.Seq > posts[0].Seq {
					posts = view.Posts[i : i+1]
				}
			}
		}
		view = spec.ThreadView{Thread: view.Thread, Posts: posts, Questions: []spec.QuestionView{}, Replies: []spec.ReplyView{}}
	}
	return readingJSON(w, r, view)
}
