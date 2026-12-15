package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// handlers maps every spec endpoint name to its implementation.
func (a *API) handlers() map[string]handler {
	hs := a.accessHandlers()
	for name, h := range map[string]handler{
		// Agent calls.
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

		// Pairing and keys.
		"pair-start": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.PairStartInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Access.PairStart(r.Context(), in.Hostname)
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, specmap.PairStartOutputToSpec(out))
		},
		"pair-poll": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.PairPollInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Access.PairPoll(r.Context(), r.PathValue("id"), in.Secret)
			if err != nil {
				return err
			}
			return ok(w, specmap.PairPollOutputToSpec(out))
		},
		"pair-approve": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.PairApproveInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Access.PairApprove(r.Context(), p.Owner, in.Code, in.Name)
			if err != nil {
				return err
			}
			return ok(w, specmap.PairApproveOutputToSpec(out))
		},
		"session-key": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.SessionKeyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Access.MintSessionKey(r.Context(), p, specmap.SessionKeyInputFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.SessionKeyOutputToSpec(out))
		},

		// Owner.
		"version": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			has, err := a.d.Access.HasOwner(r.Context())
			if err != nil {
				return err
			}
			return ok(w, spec.Version{Server: a.d.Version, API: spec.APIVersion, MinCLIVersion: a.d.MinCLIVersion, MinAppVersion: a.d.MinAppVersion, SetupNeeded: !has, Mode: a.d.Mode, Legal: a.d.LegalLinks})
		},
		"login": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.LoginInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return a.login(w, r, in.Password)
		},
		"logout": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			token := bearer(r)
			if token == "" {
				token = a.cookieValue(r, CookieName)
			}
			a.clearSession(w)
			return done(w, a.d.Signin.Signout(r.Context(), token))
		},
		"thread-view": a.threadView,
		"thread-read": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Library.MarkRead(r.Context(), p.Owner, r.PathValue("id")))
		},
		"sessions": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Access.Sessions(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, specmap.SessionListToSpec(out))
		},
		"devices": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Notify.Devices(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, specmap.DeviceListToSpec(out))
		},
		"thread-status": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ThreadStatusInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Library.SetThreadStatus(r.Context(), p.Owner, r.PathValue("id"), in.Status))
		},
		"answer": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.AnswerInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Library.Answer(r.Context(), p.Owner, r.PathValue("id"), specmap.AnswerInputFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.ReplyOutputToSpec(out))
		},
		"dismiss": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Library.Dismiss(r.Context(), p.Owner, r.PathValue("id")))
		},
		"add-reply": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ReplyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Library.AddReply(r.Context(), p.Owner, specmap.ReplyInputFromSpec(in))
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, specmap.ReplyOutputToSpec(out))
		},
		"events":        a.events,
		"events-stream": a.stream,
		"machines": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Access.Machines(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, specmap.MachineListToSpec(out))
		},
		"machine-rename": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.RenameMachineInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Access.RenameMachine(r.Context(), p.Owner, r.PathValue("id"), in.Name))
		},
		"machine-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Access.RemoveMachine(r.Context(), p.Owner, r.PathValue("id")))
		},
		"session-revoke": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Access.RevokeSession(r.Context(), p.Owner, r.PathValue("id")))
		},
		"push-config": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			return ok(w, specmap.PushConfigToSpec(a.d.Notify.Config()))
		},
		"device-register": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.DeviceInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Notify.Register(r.Context(), p.Owner, specmap.DeviceInputFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.DeviceOutputToSpec(out))
		},
		"device-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Notify.Remove(r.Context(), p.Owner, r.PathValue("id")))
		},
		"notification-test": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			n, err := a.d.Notify.Test(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			if n == 0 {
				return kernel.Unavailable("no device received the test notification").
					WithFix("allow notifications in this app, then check the log for errors")
			}
			return ok(w, nil)
		},
		"notifications": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Notify.Log(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, specmap.NotificationLogToSpec(out))
		},
	} {
		hs[name] = h
	}
	return hs
}

func done(w http.ResponseWriter, err error) error {
	if err != nil {
		return err
	}
	return ok(w, nil)
}

// waitTimeout reads ?timeout=<seconds>, clamped to [0, maxWait].
func waitTimeout(r *http.Request) time.Duration {
	v := r.URL.Query().Get("timeout")
	if v == "" {
		return defaultWait
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return defaultWait
	}
	d := time.Duration(n) * time.Second
	if d > maxWait {
		d = maxWait
	}
	return d
}
