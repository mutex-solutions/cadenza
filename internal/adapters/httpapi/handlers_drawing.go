package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (a *API) newDrawing(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.DrawingNewInput
	if err := decode(r, &in); err != nil {
		return err
	}
	up := library.UploadArtifactInput{Title: in.Title, RetryID: in.RetryID, Rule: in.Rule, MachineID: in.MachineID}
	up.SayHidden(in.Hidden)
	up.ClientID, up.ClientName = p.Client()
	return created(w)(specmap.Result(specmap.PublishOutputToSpec)(a.d.Library.NewDrawing(r.Context(), p.Owner, up, specmap.DrawingFromSpec(in.DrawingInput))))
}

func (a *API) saveDrawing(w http.ResponseWriter, r *http.Request, x library.Reach) error {
	var in spec.DrawingSaveInput
	if err := decode(r, &in); err != nil {
		return err
	}
	d := specmap.DrawingFromSpec(in.DrawingInput)
	d.BaseVersion, d.SaveID = in.BaseVersion, in.SaveID
	return respond(w)(specmap.Result(specmap.NoteSavedToSpec)(a.d.Library.SaveDrawing(r.Context(), x, d)))
}

func (a *API) drawingPictures(w http.ResponseWriter, r *http.Request, x library.Reach) error {
	var in spec.DrawingPicturesInput
	if err := decode(r, &in); err != nil {
		return err
	}
	d := specmap.DrawingFromSpec(spec.DrawingInput{DrawingViews: in.DrawingViews})
	d.BaseVersion = in.Version
	return done(w, a.d.Library.DrawingPictures(r.Context(), x, d))
}

func (a *API) draw(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.DrawInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return respond(w)(specmap.Result(specmap.NoteSavedToSpec)(a.d.Library.Draw(r.Context(), actor(p), r.PathValue("id"), specmap.DrawFromSpec(in))))
}
