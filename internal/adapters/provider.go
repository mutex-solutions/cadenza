package adapters

import (
	"net/http"

	"github.com/google/wire"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// ProviderSet builds the HTTP API and the MCP endpoint over the use cases.
var ProviderSet = wire.NewSet(
	wire.Struct(new(Services), "*"),
	NewAPI,
	NewMCP,
)

// MCP is the MCP endpoint's handler.
type MCP http.Handler

// NewMCP builds the MCP endpoint agents call.
func NewMCP(s Settings, a *access.Service, lib *library.Service, fs *files.Service, c *catalog.Service, sh *sharing.Service,
	bus *eventlog.Bus) MCP {
	return mcphttp.New(mcphttp.Deps{Access: a, Library: lib, Files: fs, Catalog: c, Sharing: sh, Bus: bus, Version: s.Version})
}

// NewAPI builds the HTTP API.
func NewAPI(s Settings, svc Services) *httpapi.API {
	return httpapi.New(httpapi.Deps{Access: svc.Access, Signin: svc.Signin, Accounts: svc.Accounts, Library: svc.Library,
		Permission: svc.Permission, Files: svc.Files, Catalog: svc.Catalog, Notify: svc.Notify, FileShare: svc.FileShare,
		Links: svc.Links, Sharing: svc.Sharing, Events: svc.Events, Bus: svc.Bus, Clock: svc.Clock, Log: svc.Log, Version: s.Version,
		MinCLIVersion: s.MinCLIVersion, MinAppVersion: s.MinAppVersion, SecureCookies: s.SecureCookies, Mode: s.Mode,
		Legal: svc.Legal, LegalLinks: s.LegalLinks, WebOrigins: s.WebOrigins, TrustedProxies: s.TrustedProxies, Human: svc.Human,
		WebSources: s.WebSources, ShareHosts: s.ShareHosts, PushApps: s.PushApps, StorageKind: s.StorageKind})
}
