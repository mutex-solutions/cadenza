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
		level, err := s.MentionLevel(r.Context(), p.Owner)
		return respond(w)(spec.MentionSettings{Level: level}, err)
	}
	hs["settings-mentions-set"] = func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
		var in spec.MentionSettings
		if err := decode(r, &in); err != nil {
			return err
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
		return done(w, s.DecideMention(r.Context(), caller(p), r.PathValue("id"), r.PathValue("person"), in.Allow))
	}
}
