package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func (a *API) mentionHandlers(hs map[string]handler) {
	s := a.d.Sharing
	hs["settings-mentions"] = func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
		return respond(w)(specmap.Result(specmap.MentionSettingsToSpec)(s.MentionSettings(r.Context(), p.Owner)))
	}
	hs["settings-mentions-set"] = func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
		var in spec.MentionSettingsInput
		if err := decode(r, &in); err != nil {
			return err
		}
		if in.Forget != "" && in.Level == "" {
			return done(w, s.ForgetMentionPermission(r.Context(), p.Owner, in.Forget))
		}
		return done(w, s.SetMentionLevel(r.Context(), p.Owner, in.Level))
	}
	hs["mention-questions"] = func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
		return respond(w)(specmap.Result(specmap.MentionQuestionsToSpec)(s.MentionQuestions(r.Context(), caller(p), r.PathValue("id"))))
	}
	hs["mention-decide"] = func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
		var in spec.MentionDecision
		if err := decode(r, &in); err != nil {
			return err
		}
		// An app that doesn't say remember told its person of this artifact alone.
		if in.Allow && !in.Remember {
			return done(w, s.AllowMentionHere(r.Context(), caller(p), r.PathValue("id"), r.PathValue("person")))
		}
		return done(w, s.DecideMention(r.Context(), caller(p), r.PathValue("id"), r.PathValue("person"), in.Allow))
	}
}
