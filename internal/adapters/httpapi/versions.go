package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// setVersionHeaders tells every client the server's version and the oldest
// CLI and app it serves, whatever the call.
func (a *API) setVersionHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set(spec.HeaderServerVersion, a.d.Version)
	if a.d.MinCLIVersion != "" {
		h.Set(spec.HeaderMinCLIVersion, a.d.MinCLIVersion)
	}
	if a.d.MinAppVersion != "" {
		h.Set(spec.HeaderMinAppVersion, a.d.MinAppVersion)
	}
}

// checkClient refuses a CLI older than MinCLIVersion with the one command
// that updates it. The CLI prints the error's message and fix, so even
// releases from before this check show it. The version call stays open, so
// `cadenza status` can still say what is wrong.
func (a *API) checkClient(r *http.Request, e spec.Endpoint) error {
	if e.Name == "version" {
		return nil
	}
	v, ok := spec.CLIVersionOf(r.UserAgent())
	if !ok || !spec.VersionOlder(v, a.d.MinCLIVersion) {
		return nil
	}
	msg, fix := spec.OutdatedCLI(v, a.d.Version, a.d.MinCLIVersion)
	return &kernel.Error{Kind: kernel.KindOutdated, Msg: msg, Fix: fix}
}

// MovedAPI answers the paths the API had before it moved under /api: an app
// or CLI that old gets "update" instead of a bare 404.
func MovedAPI(log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, tracework.Log(r.Context(), log), &kernel.Error{Kind: kernel.KindOutdated,
			Msg: "this Cadenza server is newer than your app or CLI: its API moved to /api",
			Fix: "update the Cadenza app, or the CLI with `cadenza upgrade`"})
	})
}
