package httpapi

import (
	"context"
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// archiveHandlers serve Archived: how long it is kept, what the owner saw
// there and what keeps agents from archiving.
func (a *API) archiveHandlers() map[string]handler {
	return map[string]handler{
		"archived-seen": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ArchivedSeenInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Library.SeeArchived(r.Context(), p.Owner, specmap.SeenArchives(in.Rows)))
		},
		"artifact-unsent": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.UnsentInput
			if err := decode(r, &in); err != nil {
				return err
			}
			client, _ := p.Client()
			return done(w, a.d.Library.SetUnsent(r.Context(), p.Owner, r.PathValue("id"), client, in.Unsent))
		},
		"retention": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.RetentionToSpec)(a.d.Library.Retention(r.Context(), p.Owner)))
		},
		"retention-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.RetentionInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.RetentionToSpec)(a.setRetention(r.Context(), p.Owner, in)))
		},
	}
}

// setRetention changes the settings the request names.
func (a *API) setRetention(ctx context.Context, owner kernel.OwnerID, in spec.RetentionInput) (library.RetentionSetting, error) {
	if in.ArchivedDays == nil && in.AgentsArchiveOthers == nil {
		return library.RetentionSetting{}, kernel.Invalid("nothing to change").WithFix("send archived_days or agents_archive_others")
	}
	if in.ArchivedDays != nil {
		out, err := a.d.Library.SetRetention(ctx, owner, *in.ArchivedDays)
		if err != nil || in.AgentsArchiveOthers == nil {
			return out, err
		}
	}
	return a.d.Library.SetAgentsArchiveOthers(ctx, owner, *in.AgentsArchiveOthers)
}
