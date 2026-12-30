package httpapi

import (
	"net/http"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// What an artifact's owner and the people who can edit it write in it:
// answers, comments and versions put back.

// partRoute makes a GuardShared call whose artifact is found by something in
// it. It gives the handler a resolve that takes that part, and asks with the
// least role the spec gives the call, as sharedRoute does.
type partRoute func(resolve func(library.Part) (library.Reach, error), w http.ResponseWriter, r *http.Request) error

func (a *API) partHandler(e spec.Endpoint, h partRoute) handler {
	return func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
		return h(func(part library.Part) (library.Reach, error) {
			return a.d.Library.ResolvePart(r.Context(), caller(p), part, e.Role)
		}, w, r)
	}
}

// partHandlers serve the calls that name a question, a version or a reply.
func (a *API) partHandlers() map[string]partRoute {
	type resolver = func(library.Part) (library.Reach, error)
	return map[string]partRoute{
		"answer": func(resolve resolver, w http.ResponseWriter, r *http.Request) error {
			var in spec.AnswerInput
			if err := decode(r, &in); err != nil {
				return err
			}
			id := r.PathValue("id")
			x, err := resolve(library.Part{Kind: library.PartQuestion, ID: id})
			if err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.ReplyOutputToSpec)(a.d.Library.AnswerAs(r.Context(), x, id, specmap.AnswerInputFromSpec(in))))
		},
		"add-reply": func(resolve resolver, w http.ResponseWriter, r *http.Request) error {
			var in spec.ReplyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			x, err := resolve(library.Part{Kind: library.PartPost, ID: in.PostID})
			if err != nil {
				return err
			}
			return created(w)(specmap.Result(specmap.ReplyOutputToSpec)(a.d.Library.AddReplyAs(r.Context(), x, specmap.ReplyInputFromSpec(in))))
		},
		"reply-take-back": func(resolve resolver, w http.ResponseWriter, r *http.Request) error {
			id := r.PathValue("id")
			x, err := resolve(library.Part{Kind: library.PartReply, ID: id})
			if err != nil {
				return err
			}
			return done(w, a.d.Library.TakeBackAs(r.Context(), x, id))
		},
	}
}

func (a *API) sendAnswers(w http.ResponseWriter, r *http.Request, x library.Reach) error {
	var in spec.SendAnswersInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return respond(w)(specmap.Result(specmap.SendAnswersOutputToSpec)(a.d.Library.SendAnswersAs(r.Context(), x, specmap.SendAnswersInputFromSpec(in))))
}

// putBack adds an earlier version again as the newest one.
func (a *API) putBack(w http.ResponseWriter, r *http.Request, x library.Reach) error {
	var in spec.PutBackInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return created(w)(specmap.Result(specmap.PublishOutputToSpec)(a.d.Library.PutBackAs(r.Context(), x, library.PutBackInput(in))))
}

// saveNote stores a note's text for who may edit it. An app that doesn't show
// authors would mix up whose words are whose, so it is told to update before
// anything is stored.
func (a *API) saveNote(w http.ResponseWriter, r *http.Request, x library.Reach) error {
	if !showsAuthors(r) {
		return needsUpdate(kernel.KindConflict, x.ArtifactID())
	}
	var in struct {
		spec.NoteSaveInput
		Body *string `json:"body"` // left out, it would clear the note
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Body == nil {
		return kernel.Invalid("body is required").WithFix("send the note's whole text, \"\" to clear it")
	}
	in.NoteSaveInput.Body = *in.Body
	return respond(w)(specmap.Result(specmap.NoteSavedToSpec)(a.d.Library.SaveNote(r.Context(), x, specmap.NoteSaveFromSpec(in.NoteSaveInput))))
}

func needsUpdate(kind kernel.Kind, artifactID string) error {
	return &kernel.Error{Kind: kind, Reason: kernel.ReasonNeedsUpdate, ArtifactID: artifactID,
		Msg: "update the app to open this", Fix: "it opens in the browser"}
}

// viewWithAuthors is v with the names of the people who wrote in it beside its
// owner. An app that doesn't say it shows them (spec.HeaderAppShows) would
// give their words as the owner's, so it is told to update instead.
func (a *API) viewWithAuthors(r *http.Request, x library.Reach, v library.ThreadView) (spec.ThreadView, error) {
	people, err := a.d.Sharing.Authors(r.Context(), x, v)
	if err != nil {
		return spec.ThreadView{}, err
	}
	if len(people) > 0 && !showsAuthors(r) {
		// Older apps keep retrying a read that ends in a conflict.
		return spec.ThreadView{}, needsUpdate(kernel.KindForbidden, v.Thread.ID)
	}
	if !showsAuthors(r) {
		// An older app gives every comment as the owner's: the words say whose it is.
		for i := range v.Replies {
			if agent := v.Replies[i].AuthorAgent; agent != "" {
				v.Replies[i].Text = specmap.OwnerAgentLabel(agent, "") + " commented: " + v.Replies[i].Text
			}
		}
	}
	if !shows(r, spec.FeatureTemplates) && v.Thread.Kind == spec.KindPage {
		v.Thread.Kind = spec.KindPost
	}
	if !shows(r, spec.FeatureDrawings) && v.Thread.Kind == spec.KindDrawing {
		v.Thread.Kind = spec.KindUpload
	}
	owner, err := a.d.Sharing.OwnerHandle(r.Context(), x, v)
	if err != nil {
		return spec.ThreadView{}, err
	}
	return specmap.ThreadViewWithAuthors(v, owner, func(id kernel.OwnerID) (sharing.Person, bool, bool) {
		p, ok := people[id]
		return p, id == x.Caller(), ok
	}), nil
}

func showsAuthors(r *http.Request) bool { return shows(r, spec.ShowsAuthors) }
func shows(r *http.Request, word string) bool {
	for s := range strings.SplitSeq(r.Header.Get(spec.HeaderAppShows), ",") {
		if strings.TrimSpace(s) == word {
			return true
		}
	}
	return false
}

func (a *API) sharedComment(w http.ResponseWriter, r *http.Request, x library.Reach) error {
	var in spec.SharedCommentInput
	if err := decodeBody(r, &in, true); err != nil {
		return err
	}
	id, err := a.d.Library.SharedComment(r.Context(), x, in.Text)
	return created(w)(spec.SharedCommentOutput{Mentions: &[]spec.MentionResult{}, ReplyID: id}, err)
}

func (a *API) sharedNoteSave(w http.ResponseWriter, r *http.Request, x library.Reach) error {
	var in spec.SharedNoteInput
	if err := decodeBody(r, &in, true); err != nil {
		return err
	}
	if in.Body == nil {
		return kernel.Invalid("body is required").WithFix("send the note's whole text")
	}
	return respond(w)(specmap.Result(specmap.NoteSavedToSpec)(a.d.Library.SharedNoteSave(r.Context(), x, in.BaseVersion, *in.Body)))
}
