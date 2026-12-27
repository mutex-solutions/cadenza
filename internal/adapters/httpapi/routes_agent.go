package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// agentRoutes are the agent calls: show, ask, wait, replies, threads and files.
func (a *API) agentRoutes() map[string]handler {
	return map[string]handler{
		"post": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ShowInput
			if err := decode(r, &in); err != nil {
				return err
			}
			post := specmap.ShowInputFromSpec(in)
			if prior := r.Header.Get(spec.HeaderMCPRetry); prior != "" && in.RetryID != "" {
				post = specmap.MCPPost(in, p.ExternalID, prior)
			}
			out, err := a.d.Library.Show(r.Context(), actor(p), post)
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, specmap.ShowOutputToSpec(out, a.d.Sharing.PostMentions(r.Context(), actor(p), out)))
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
			return ok(w, inboxFor(r, specmap.ResponsesOutputToSpec(out)))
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
		"files": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.ReplyFilesToSpec)(a.d.Library.ReplyFiles(r.Context(), actor(p), r.PathValue("id"))))
		},
		"done": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.DoneInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.DoneOutputToSpec)(a.d.Library.Done(r.Context(), actor(p), r.PathValue("id"), in.Summary)))
		},
		"archive": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Library.Archive(r.Context(), actor(p), r.PathValue("id")))
		},
		"threads":  a.listThreads,
		"upload":   a.upload,
		"file-url": a.fileURL,
		"pictures": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			sharp, err := a.d.Files.KeepSharp(r.Context(), p.Owner)
			return respond(w)(spec.Pictures{KeepSharp: sharp}, err)
		},
	}
}

func (a *API) listThreads(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	if p.Role == accessdomain.RoleSession {
		return respond(w)(specmap.Result(specmap.ThreadListToSpec)(a.d.Library.AgentThreads(r.Context(), actor(p))))
	}
	q := r.URL.Query()
	inbox, err := a.d.Library.Inbox(r.Context(), p.Owner, q.Get("archived") == "1")
	if err != nil {
		return err
	}
	if q.Get("ids") != "true" {
		return ok(w, specmap.ThreadListToSpec(inbox))
	}
	ids := make([]string, len(inbox.Threads))
	for i, t := range inbox.Threads {
		ids[i] = t.ID
	}
	return readingJSON(w, r, spec.ThreadList{Threads: []spec.ThreadSummary{}, IDs: ids})
}
