package adapters

import (
	"log/slog"
	"net/netip"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/links"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Settings are what the transport tells clients: versions, the mode and the
// legal links. The composition root fills them from the environment.
type Settings struct {
	Version       string
	MinCLIVersion string
	MinAppVersion string
	// ServerName is how this server names itself to sources it connects to.
	ServerName string
	// Addresses lists where clients reach this server (Local mode).
	Addresses     func() []spec.ServerAddress
	SecureCookies bool
	Mode          string // spec.ModeLocal or spec.ModePublic, told to the apps
	LegalLinks    spec.Legal
	// WebOrigins are the web app's origins on other hosts (the hosted
	// shape's CADENZA_WEB_URL and CADENZA_CORS_ORIGINS); browsers there may
	// make changes like the API's own origin.
	WebOrigins []string
	// TrustedProxies are the proxies whose X-Forwarded-For names the client.
	TrustedProxies []netip.Prefix
	// WebSources lets this server's own web app add other servers.
	WebSources bool
	// HostedOff hides Cadenza Hosted (CADENZA_HOSTED=off).
	HostedOff bool
	// ShareHosts are the hosts this server's links use.
	ShareHosts []string
	// PushApps is set when the server can notify the phone apps.
	PushApps bool
	// StorageKind names where files are kept: disk or S3.
	StorageKind string
	// AgentWritesPerMinute limits each agent session's writes: 0 is the
	// default, below 0 none (the benchmark's throwaway server).
	AgentWritesPerMinute int
}

// Services are the use cases the HTTP API calls.
type Services struct {
	Access     *access.Service
	Signin     *access.Signin
	Accounts   *account.Service
	Library    *library.Service
	Permission *permission.Service
	Files      *files.Service
	Catalog    *catalog.Service
	Notify     *notify.Service
	FileShare  *fileshare.Service
	Links      *links.Service
	Sharing    *sharing.Service
	Legal      *legal.Service
	Events     eventlogdomain.Reader
	Bus        *eventlog.Bus
	Clock      kernel.Clock
	Log        *slog.Logger
	// Human checks the web app's public forms (Cloudflare Turnstile).
	Human httpapi.HumanCheck
}
