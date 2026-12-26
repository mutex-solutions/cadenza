package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func artifactActor(r *http.Request, p *accessdomain.Principal) library.Actor {
	a := actor(p)
	a.Originals = r.URL.Query().Get("originals") == "true"
	return a
}

// accessHandlers serve who can read what: agents listing, reading and asking
// for artifacts, and the owner's level, rules, grants, requests and mutes.
func (a *API) accessHandlers() map[string]handler {
	return map[string]handler{
		"artifacts": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.ArtifactListToSpec)(a.d.Library.Artifacts(r.Context(), artifactActor(r, p))))
		},
		"artifact": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.ArtifactContentToSpec)(a.d.Library.ReadArtifact(r.Context(), artifactActor(r, p), r.PathValue("id"), r.URL.Query().Get("decisions_before"))))
		},
		"artifact-request":    a.artifactRequest,
		"access-request-wait": a.requestWait,
		"access": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.AccessSettingsToSpec)(a.d.Permission.Settings(r.Context(), p.Owner)))
		},
		"access-level": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.AccessLevelInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.AccessLevelOutputToSpec)(a.d.Permission.SetLevel(r.Context(), p.Owner, in.Level)))
		},
		"access-agents-edit": a.agentsEdit,
		"artifact-access": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.ArtifactAccessToSpec)(a.d.Library.ArtifactAccess(r.Context(), p.Owner, r.PathValue("id"))))
		},
		"artifact-access-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ArtifactAccessInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Permission.SetArtifactAccess(r.Context(), p.Owner, r.PathValue("id"), specmap.ArtifactAccessInputFromSpec(in)))
		},
		"grants": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.GrantListToSpec)(a.d.Permission.Grants(r.Context(), p.Owner)))
		},
		"grant-add": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.GrantInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.GrantOutputToSpec)(a.d.Permission.AddGrant(r.Context(), p.Owner, specmap.GrantInputFromSpec(in))))
		},
		"grant-edit": a.grantEdit,
		"grant-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Permission.RemoveGrant(r.Context(), p.Owner, r.PathValue("id")))
		},
		"access-requests": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.AccessRequestListToSpec)(a.d.Permission.Requests(r.Context(), p.Owner)))
		},
		"access-request-decide": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.DecideInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Permission.DecideRequest(r.Context(), p.Owner, r.PathValue("id"), in.Decision))
		},
		"access-request-undo": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Permission.UndoDecision(r.Context(), p.Owner, r.PathValue("id")))
		},
		"mutes": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.MuteListToSpec)(a.d.Permission.Mutes(r.Context(), p.Owner)))
		},
		"mute-add": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.MuteInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.MuteToSpec)(a.d.Permission.AddMute(r.Context(), p.Owner, specmap.MuteInputFromSpec(in))))
		},
		"mute-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Permission.RemoveMute(r.Context(), p.Owner, r.PathValue("id")))
		},
	}
}

// agentsEdit sets whether the owner's agents edit each other's work.
func (a *API) agentsEdit(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.AgentsEditInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return respond(w)(specmap.Result(specmap.AccessSettingsToSpec)(a.d.Permission.SetAgentsEdit(r.Context(), p.Owner, in.AgentsEdit)))
}

// fileURL signs a download link: for the owner any stored file, for an
// agent only a file of an artifact it can read.
func (a *API) fileURL(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	sha, name := r.PathValue("sha256"), r.URL.Query().Get("name")
	if p.Role == accessdomain.RoleSession {
		return respond(w)(specmap.Result(specmap.FileURLToSpec)(a.d.Library.AgentFileURL(r.Context(), actor(p), sha, name)))
	}
	return respond(w)(specmap.Result(specmap.FileURLToSpec)(a.d.Files.DownloadURL(r.Context(), p.Owner, sha, name)))
}

// upload signs uploads: for the owner every new file; for an agent, a stored
// file shows as existing only if it may use it (see library.AgentPrepareUpload).
func (a *API) upload(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.UploadRequest
	if err := decode(r, &in); err != nil {
		return err
	}
	if p.Role == accessdomain.RoleSession {
		return respond(w)(specmap.Result(specmap.UploadResponseToSpec)(a.d.Library.AgentPrepareUpload(r.Context(), actor(p), in.Files)))
	}
	return respond(w)(specmap.Result(specmap.UploadResponseToSpec)(a.d.Files.PrepareUpload(r.Context(), p.Owner, in.Files)))
}

// artifactRequest asks the owner to let the agent's session read an
// artifact, or edit it.
func (a *API) artifactRequest(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.OpenRequestInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return respond(w)(specmap.Result(specmap.OpenRequestOutputToSpec)(a.d.Library.RequestAccess(r.Context(), artifactActor(r, p), r.PathValue("id"), in.Reason, in.Edit)))
}

// grantEdit switches a session's access between reading and editing.
func (a *API) grantEdit(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.GrantEditInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return done(w, a.d.Permission.SetGrantEdit(r.Context(), p.Owner, r.PathValue("id"), specmap.GrantEditInputFromSpec(in)))
}
