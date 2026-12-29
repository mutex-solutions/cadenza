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

// sharedHandler serves a GuardShared call: x is what the caller may do with
// the artifact the path names.
type sharedHandler func(w http.ResponseWriter, r *http.Request, x library.Reach) error

// sharedRoute asks who may open the artifact before h runs, with the least
// role the spec gives the call. New makes every GuardShared route with it, and
// no other.
func (a *API) sharedRoute(e spec.Endpoint, h sharedHandler) handler {
	return func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
		x, err := a.d.Library.Resolve(r.Context(), caller(p), r.PathValue("id"), e.Role)
		if err != nil {
			return err
		}
		return h(w, r, x)
	}
}

func caller(p *accessdomain.Principal) library.Caller {
	return library.Caller{Account: p.Owner, SessionID: p.SessionID, MachineID: p.MachineID, MachineName: p.MachineName, Agent: p.Agent}
}

// addShared adds the GuardShared handlers to hs. A call that has that guard and
// no handler here, or a handler here and another guard, stops the server from
// starting: it would answer without asking who may open the artifact.
func (a *API) addShared(hs map[string]handler) {
	shared, parts := a.sharedHandlers(), a.partHandlers()
	for _, e := range spec.Endpoints {
		h, ok := shared[e.Name]
		part, byPart := parts[e.Name]
		if ok && byPart || (ok || byPart) != (e.Guard == spec.GuardShared) {
			panic("httpapi: guard and handler of endpoint " + e.Name + " don't fit")
		}
		if ok {
			hs[e.Name] = a.sharedRoute(e, h)
		}
		if byPart {
			hs[e.Name] = a.partHandler(e, part)
		}
	}
}

// sharedHandlers serve an artifact to its owner and the people it is shared with.
func (a *API) sharedHandlers() map[string]sharedHandler {
	lib := a.d.Library
	star := func(on bool) sharedHandler {
		return func(w http.ResponseWriter, r *http.Request, x library.Reach) error {
			return done(w, lib.StarShared(r.Context(), x, on))
		}
	}
	return map[string]sharedHandler{
		"shared-comment":   a.sharedComment,
		"shared-note-save": a.sharedNoteSave,
		"member-agents-set": func(w http.ResponseWriter, r *http.Request, x library.Reach) error {
			var in spec.MemberAgentsInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, lib.SetMemberAgents(r.Context(), x, in.On))
		},
		"thread-view":       a.threadView,
		"send-answers":      a.sendAnswers,
		"artifact-put-back": a.putBack,
		"star":              star(true),
		"unstar":            star(false),
		"thread-read": func(w http.ResponseWriter, r *http.Request, x library.Reach) error {
			return done(w, lib.ReadShared(r.Context(), x))
		},
		"sharing": func(w http.ResponseWriter, r *http.Request, x library.Reach) error {
			return respond(w)(specmap.Result(specmap.ArtifactSharingToSpec)(a.d.Sharing.Sharing(r.Context(), x)))
		},
		"member-file": func(w http.ResponseWriter, r *http.Request, x library.Reach) error {
			return respond(w)(specmap.Result(specmap.FileURLToSpec)(lib.SharedFile(r.Context(), x, r.PathValue("sha256"), r.URL.Query().Get("name"))))
		},
		"shared-leave": func(w http.ResponseWriter, r *http.Request, x library.Reach) error {
			return done(w, a.d.Sharing.Leave(r.Context(), x))
		},
		"shared-artifact-report": a.reportOriginal,
		"note-text": func(w http.ResponseWriter, r *http.Request, x library.Reach) error {
			return respond(w)(specmap.Result(specmap.NoteTextToSpec)(lib.NoteText(r.Context(), x)))
		},
		"drawing-save": a.saveDrawing, "drawing-pictures": a.drawingPictures,
		"note-save": a.saveNote,
	}
}

// give opens one of the caller's own artifacts to a person.
func (a *API) give(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.ShareGiveInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return respond(w)(specmap.Result(specmap.GivenToSpec)(a.d.Sharing.Give(r.Context(), caller(p), r.PathValue("id"), specmap.GiveInputFromSpec(in))))
}

func (a *API) artifactPeople(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	return respond(w)(specmap.Result(specmap.ArtifactPeopleToSpec)(a.d.Sharing.AgentPeople(r.Context(), actor(p), r.PathValue("id"))))
}

// Agents receive only the public part of a trace.
func (a *API) trace(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	before, err := numberParam(r, "before")
	if err != nil {
		return err
	}
	limit, err := numberParam(r, "limit")
	if err != nil {
		return err
	}
	if p.SessionID != "" {
		return respond(w)(specmap.Result(specmap.TraceToSpec)(a.d.Sharing.AgentTrace(r.Context(), actor(p), r.PathValue("id"), before, int(min(limit, 1<<20)))))
	}
	return respond(w)(specmap.Result(specmap.TraceToSpec)(a.d.Sharing.Trace(r.Context(), caller(p), r.PathValue("id"), before, int(min(limit, 1<<20)))))
}

// firstShare serves what the owner is told before an artifact's first share.
func (a *API) firstShare(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	return respond(w)(specmap.Result(specmap.FirstShareToSpec)(a.d.Library.FirstShare(r.Context(), caller(p), r.PathValue("id"))))
}

// numberParam is a whole number of the query string, 0 when it isn't there.
func numberParam(r *http.Request, name string) (int64, error) {
	s := r.URL.Query().Get(name)
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, kernel.Invalid("%s %q is not a number", name, s)
	}
	return n, nil
}
