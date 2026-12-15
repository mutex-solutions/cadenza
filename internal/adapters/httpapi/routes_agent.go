package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// agentRoutes are the agent calls: show, ask, wait, replies, threads, templates and files.
func (a *API) agentRoutes() map[string]handler {
	return map[string]handler{
		"post": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ShowInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Library.Show(r.Context(), actor(p), specmap.ShowInputFromSpec(in))
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, specmap.ShowOutputToSpec(out))
		},
		"ask": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.AskInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Library.Ask(r.Context(), actor(p), specmap.AskInputFromSpec(in))
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, specmap.AskOutputToSpec(out))
		},
		"wait": a.wait,
		"inbox": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Library.Responses(r.Context(), actor(p))
			if err != nil {
				return err
			}
			return ok(w, specmap.ResponsesOutputToSpec(out))
		},
		"responses-ack": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.AckInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Library.Acknowledge(r.Context(), actor(p), specmap.AckInputFromSpec(in)))
		},
		"reply": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.AgentReplyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Library.AgentReply(r.Context(), actor(p), r.PathValue("id"), in.Text))
		},
		"done": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.DoneInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Library.Done(r.Context(), actor(p), r.PathValue("id"), in.Summary))
		},
		"threads": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var out spec.ThreadList
			var err error
			if p.Role == accessdomain.RoleSession {
				out, err = specmap.Result(specmap.ThreadListToSpec)(a.d.Library.AgentThreads(r.Context(), actor(p)))
			} else {
				out, err = specmap.Result(specmap.ThreadListToSpec)(a.d.Library.Inbox(r.Context(), p.Owner, r.URL.Query().Get("archived") == "1"))
			}
			if err != nil {
				return err
			}
			return ok(w, out)
		},
		"templates": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Catalog.List(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, specmap.TemplateListToSpec(out))
		},
		"template": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Catalog.Get(r.Context(), p.Owner, r.PathValue("name"))
			if err != nil {
				return err
			}
			return ok(w, specmap.TemplateInfoToSpec(out))
		},
		"add-template": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.MakeTemplateInput
			if err := decode(r, &in); err != nil {
				return err
			}
			source := catalogdomain.SourceOwner
			if p.Role == accessdomain.RoleSession {
				source = catalogdomain.SourceAgent
			}
			out, err := a.d.Catalog.Make(r.Context(), p.Owner, source, in.Definition)
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, specmap.MakeTemplateOutputToSpec(out))
		},
		"upload":   a.upload,
		"file-url": a.fileURL,
	}
}
