package cli

import (
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// versionNote is what `cadenza status` says when this CLI and the server do
// not match: the same text the server sends an outdated CLI, or the notice
// for a CLI from a later release than the server. Empty when they match.
func versionNote(cli string, v spec.Version) string {
	switch {
	case spec.VersionOlder(cli, v.MinCLIVersion):
		msg, fix := spec.OutdatedCLI(cli, v.Server, v.MinCLIVersion)
		return msg + "; " + fix
	case spec.ReleaseNewer(cli, v.Server):
		msg, fix := spec.NewerCLI(cli, v.Server)
		return msg + "; " + fix
	}
	return ""
}

// serverRelease is the version a server says it has, for an error: only one
// that looks like a version is repeated.
func serverRelease(v string) string {
	if len(v) > 64 || !kernel.HintWord(strings.ReplaceAll(v, ".", "")) {
		return "an unknown version"
	}
	return v
}

// explainNewer adds to an error from a server of an earlier release that
// this CLI is the newer one: a call or a field the server does not know yet
// is the likely cause. The server's own fix, when it has one, comes first.
func (a *App) explainNewer(ke *kernel.Error, serverVersion string) *kernel.Error {
	if ke.Kind == kernel.KindOutdated || !spec.ReleaseNewer(a.Version, serverVersion) {
		return ke
	}
	msg, fix := spec.NewerCLI(a.Version, serverVersion)
	ke.Msg += " (" + msg + ")"
	if ke.Fix == "" {
		ke.Fix = fix
	}
	return ke
}
