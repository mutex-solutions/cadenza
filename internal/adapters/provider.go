package adapters

import (
	"net/http"

	"github.com/google/wire"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
)

// ProviderSet builds the HTTP API and the MCP endpoint over the use cases.
var ProviderSet = wire.NewSet(
	wire.Struct(new(Services), "*"),
	NewAPI,
	NewMCP,
)

// MCP is the MCP endpoint's handler.
type MCP http.Handler

// NewMCP builds the MCP endpoint agents call. Its waits count with the
// API's open calls and end with its streams.
func NewMCP(s Settings, svc Services, api *httpapi.API) MCP {
	return mcphttp.New(mcphttp.Deps{Access: svc.Access, Library: svc.Library, Files: svc.Files, Catalog: svc.Catalog,
		Sharing: svc.Sharing, Bus: svc.Bus, Version: s.Version, HoldOpen: api.HoldOpen, AllowWrite: api.AllowAgentWrite,
		AllowAccount: api.AllowAccount, StreamContext: api.StreamContext})
}

// NewAPI builds the HTTP API.
func NewAPI(s Settings, svc Services) *httpapi.API {
	return httpapi.New(httpapi.Deps{Access: svc.Access, Signin: svc.Signin, Accounts: svc.Accounts, Library: svc.Library,
		Permission: svc.Permission, Files: svc.Files, Catalog: svc.Catalog, Notify: svc.Notify, FileShare: svc.FileShare,
		Links: svc.Links, Sharing: svc.Sharing, Events: svc.Events, Bus: svc.Bus, Clock: svc.Clock, Log: svc.Log, Version: s.Version,
		MinCLIVersion: s.MinCLIVersion, MinAppVersion: s.MinAppVersion, Addresses: s.Addresses, ServerName: s.ServerName, ServerID: s.ServerID, SecureCookies: s.SecureCookies, Mode: s.Mode,
		Legal: svc.Legal, LegalLinks: s.LegalLinks, WebOrigins: s.WebOrigins, TrustedProxies: s.TrustedProxies, Human: svc.Human,
		WebSources: s.WebSources, HostedOff: s.HostedOff, ShareHosts: s.ShareHosts, PageOrigins: s.PageOrigins, PushApps: s.PushApps, StorageKind: s.StorageKind,
		AgentWritesPerMinute: s.AgentWritesPerMinute})
}
