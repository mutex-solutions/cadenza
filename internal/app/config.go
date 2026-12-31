package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/observe"
	"github.com/mutex-solutions/cadenza/internal/adapters/publicpage"
	"github.com/mutex-solutions/cadenza/internal/domain/linksdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// The oldest CLI and phone app this release serves (RELEASING.md,
// "Deprecation policy"). Raise them only for a change older clients cannot
// handle; a self-hoster can still override them.
const (
	DefaultMinCLIVersion = "0.1.0"
	DefaultMinAppVersion = "0.1.0"
)

// DefaultAndroidAppURL is where the Android app is published until it is on Google Play.
const DefaultAndroidAppURL = "https://github.com/mutex-solutions/cadenza/releases/latest"

// Config is read from CADENZA_* and OTEL_* environment variables (EnvVars; docs/reference/configuration.md).
type Config struct {
	secretKey []byte
	autoKey   string
	keyPlace  string   // where the key comes from: its file in full, or CADENZA_SECRET_KEY
	passedBy  []string // settings only 1 switches on that hold another word
	traces    traceConfig
	Addr      string // listen address, e.g. ":24411"; empty until ResolveListen when CADENZA_ADDR is unset
	autoAddr  bool   // CADENZA_ADDR unset: the port comes from the data folder
	autoURL   bool   // CADENZA_PUBLIC_URL unset: http://localhost and the picked port
	PublicURL string // how phones and agents reach this server, e.g. https://cadenza.example.com
	Database  string // "sqlite:<path>" or "postgres://…"
	DataDir   string // local files: the SQLite database and trial-mode blobs
	// DatabaseLockWait is how long a starting server waits for a Postgres
	// writer lock another session holds (CADENZA_DATABASE_LOCK_WAIT).
	DatabaseLockWait time.Duration
	// Mode is local or public; LoadConfig settles it from
	// CADENZA_MODE and the addresses (see resolveMode).
	Mode string
	// Discovery advertises this server on the local network for apps to find
	// (CADENZA_DISCOVERY); on by default in Local mode, off in Public mode
	// unless set to on.
	Discovery    bool
	discoverySet bool // CADENZA_DISCOVERY was set, so it doesn't follow the mode
	container    bool // the server runs in a container (InContainer)
	// WebSources lets this server's own web app add other servers as sources
	// (CADENZA_WEB_SOURCES); on by default in Local mode, off in Public mode.
	// Other apps can always add this server.
	WebSources    bool
	webSourcesSet bool  // CADENZA_WEB_SOURCES was set, so it doesn't follow the mode
	HomePassword  *bool // nil leaves the choice to the owner

	S3 S3Config // object storage; when Bucket is empty, files are kept on local disk (trial mode)

	VAPIDSubject      string // contact for Web Push, e.g. mailto:you@example.com
	ExpoEnabled       bool   // send to the Android app through Expo push
	ExpoAccessToken   string // the self-hoster's own Expo access token (optional)
	FCMServiceAccount string // path to the self-hoster's Firebase service account JSON (optional)
	// PushRelay is the push relay for the official iOS and Android apps;
	// empty when turned off with CADENZA_PUSH_RELAY=off.
	PushRelay string
	// WebPushServices are the hosts browsers' push subscriptions may point
	// at (CADENZA_WEBPUSH_SERVICES); empty means the browsers' own services.
	WebPushServices []string

	Apps linksdomain.Apps // the phone apps this server's links open directly
	// GetApp is where public pages send phones that don't have the app yet.
	GetApp publicpage.GetApp

	MinCLIVersion string // older CLIs are refused with the command that updates them
	MinAppVersion string // older phone apps ask to be updated

	// SSOAllowHTTP accepts an SSO provider without TLS, for trying SSO with
	// a provider on the same machine; never in production.
	SSOAllowHTTP bool
	// SSOAllowLoopback (CADENZA_SSO_ALLOW_LOOPBACK=1) lets the SSO provider
	// be on this computer, for tests and trials; never in production.
	SSOAllowLoopback bool
	// ShareHostsLoopback (CADENZA_SHARE_HOSTS_LOOPBACK=1) lets share hosts be
	// on this computer, for tests and trials; share hosts are otherwise
	// reached only on public addresses. Never in production.
	ShareHostsLoopback bool
	// HostedOff (CADENZA_HOSTED=off) removes Cadenza Hosted from this
	// server's apps, for companies that want no outside service named.
	HostedOff bool
	// UpdateCheck is on, off or log (CADENZA_UPDATE_CHECK, DO_NOT_TRACK).
	UpdateCheck string
	// InstallMethod is compose (CADENZA_INSTALL_METHOD), or what
	// cmd/cadenza-server finds out: homebrew, binary or unknown.
	InstallMethod string
	Accounts      AccountsConfig // the mode, email and limits
	// AgentWritesPerMinute limits each agent session's writes: 0 is the
	// default (600), below 0 none, also for a person's small writes. No
	// variable sets it: only cadenza-bench turns it off on its throwaway
	// server, to measure writes.
	AgentWritesPerMinute int

	// TrustedProxies are the reverse proxies in front of the server
	// (CADENZA_TRUSTED_PROXIES): only their X-Forwarded-For is believed.
	TrustedProxies []netip.Prefix

	// AgentKeys lets agents' programs use a key a person sends (keys.go).
	AgentKeys bool

	MetricsToken string // turns on /metrics, for scrapers that send it as a Bearer token
	LogFormat    string // "text" (default) or "json"
	LogLevel     string // "info" (default), "debug", "warn" or "error"

	// InviteDomains, when set, are the only email domains share invites go
	// to (servers that allow SSO only set their allowed domains).
	InviteDomains []string
	Hosted        Hosted // the web app's address, allowed web origins, legal links (hosted.go)
}

// DefaultPushRelay is the push relay the official apps use. It carries a
// kind, an id and a count, and a title and body unless the owner chose "No names".
const DefaultPushRelay = "https://push.mutex.solutions"

// minMetricsToken is the shortest accepted CADENZA_METRICS_TOKEN.
const minMetricsToken = 16

// S3Config is any S3-compatible store.
type S3Config struct {
	Endpoint       string
	PublicEndpoint string
	Region         string
	Bucket         string
	AccessKey      string
	SecretKey      string
	Checksum       string // "sha256" (default) or "none" for stores that reject checksums (Backblaze B2)
	SetCORS        bool   // write the bucket's CORS rule for the web app's origins at start
}

// LoadConfig reads the environment through getenv (os.Getenv in production).
func LoadConfig(getenv func(string) string) (Config, error) {
	get := func(k string) string {
		if v := strings.TrimSpace(getenv(k)); v != "" {
			return v
		}
		return envDefault(k)
	}
	c := Config{
		traces:    traceSettings(get),
		Apps:      phoneApps(get),
		GetApp:    publicpage.GetApp{IOS: get("CADENZA_APP_IOS_URL"), Android: get("CADENZA_APP_ANDROID_URL")},
		Addr:      get("CADENZA_ADDR"),
		PublicURL: strings.TrimRight(get("CADENZA_PUBLIC_URL"), "/"),
		DataDir:   get("CADENZA_DATA_DIR"),
		Mode:      strings.ToLower(get("CADENZA_MODE")),
		S3:        s3Config(get),
		passedBy:  passedBy(getenv),

		VAPIDSubject:       get("CADENZA_VAPID_SUBJECT"),
		ExpoEnabled:        get("CADENZA_EXPO") == "1" || get("CADENZA_EXPO_ACCESS_TOKEN") != "",
		ExpoAccessToken:    get("CADENZA_EXPO_ACCESS_TOKEN"),
		FCMServiceAccount:  get("CADENZA_FCM_SERVICE_ACCOUNT_FILE"),
		WebPushServices:    splitList(get("CADENZA_WEBPUSH_SERVICES")),
		MinCLIVersion:      get("CADENZA_MIN_CLI_VERSION"),
		MinAppVersion:      get("CADENZA_MIN_APP_VERSION"),
		SSOAllowHTTP:       get("CADENZA_SSO_ALLOW_HTTP") == "1",
		SSOAllowLoopback:   get("CADENZA_SSO_ALLOW_LOOPBACK") == "1",
		ShareHostsLoopback: get("CADENZA_SHARE_HOSTS_LOOPBACK") == "1",
		MetricsToken:       get("CADENZA_METRICS_TOKEN"),
		LogFormat:          get("CADENZA_LOG_FORMAT"),
		LogLevel:           get("CADENZA_LOG_LEVEL"),
	}
	c.UpdateCheck, c.InstallMethod = loadUpdateCheck(get)
	var err error
	if err = c.loadOurServices(get); err != nil {
		return c, err
	}
	if c.TrustedProxies, err = parseProxies(get("CADENZA_TRUSTED_PROXIES")); err != nil {
		return c, err
	}
	if c.Database = get("CADENZA_DATABASE"); c.Database == "" {
		c.Database = "sqlite:" + strings.TrimRight(c.DataDir, "/") + "/cadenza.db"
	}
	if err = c.loadKey(getenv); err != nil {
		return c, err
	}
	if c.DatabaseLockWait, err = parseLockWait(get("CADENZA_DATABASE_LOCK_WAIT")); err != nil {
		return c, err
	}
	if c.Accounts, err = loadAccounts(get); err != nil {
		return c, err
	}
	c.InviteDomains = lowerList(splitList(get("CADENZA_INVITE_DOMAINS")))
	discoverySet, discoveryOn, err := parseDiscovery(getenv("CADENZA_DISCOVERY"))
	if err != nil {
		return c, err
	}
	sourcesSet, sourcesOn, err := parseOnOff("CADENZA_WEB_SOURCES", getenv("CADENZA_WEB_SOURCES"))
	if err != nil {
		return c, err
	}
	c.defaultAddresses()
	c.Hosted = loadHosted(get, c.PublicURL)
	if err := c.validate(); err != nil {
		return c, err
	}
	if err := c.resolveMode(); err != nil {
		return c, err
	}
	if c.AgentKeys, err = agentKeys(get(agentKeysVar), c.PublicURL); err != nil {
		return c, err
	}
	if err := c.loadHomePassword(getenv("CADENZA_HOME_PASSWORD")); err != nil {
		return c, err
	}
	c.applyNetworkDefaults(discoverySet, discoveryOn, sourcesSet, sourcesOn)
	return c, nil
}

// loadOurServices reads whether the server uses the push relay and Cadenza
// Hosted, both on unless switched off.
func (c *Config) loadOurServices(get func(string) string) (err error) {
	if c.PushRelay = strings.TrimRight(get("CADENZA_PUSH_RELAY"), "/"); strings.EqualFold(c.PushRelay, "off") {
		c.PushRelay = ""
	}
	c.HostedOff, err = switchedOff("CADENZA_HOSTED", get("CADENZA_HOSTED"))
	return err
}

func (c *Config) applyNetworkDefaults(discoverySet, discoveryOn, sourcesSet, sourcesOn bool) {
	c.discoverySet = discoverySet
	if discoverySet {
		c.Discovery = discoveryOn
	} else {
		c.Discovery = c.Local()
	}
	c.WebSources, c.webSourcesSet = c.Local(), sourcesSet
	if sourcesSet {
		c.WebSources = sourcesOn
	}
}

func (c Config) validate() error {
	u, err := url.Parse(c.PublicURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("CADENZA_PUBLIC_URL %q must be an http(s) URL such as https://cadenza.example.com", c.PublicURL)
	}
	if err := checkDatabase(c.Database); err != nil {
		return err
	}
	if c.S3.Bucket != "" && (c.S3.AccessKey == "" || c.S3.SecretKey == "") {
		return fmt.Errorf("CADENZA_S3_BUCKET is set, so CADENZA_S3_ACCESS_KEY and CADENZA_S3_SECRET_KEY are required")
	}
	if c.S3.Checksum != "sha256" && c.S3.Checksum != "none" {
		return fmt.Errorf("CADENZA_S3_CHECKSUM must be sha256 or none")
	}
	if err := c.Hosted.validate(); err != nil {
		return err
	}
	return c.validateOps()
}

// checkDatabase checks how CADENZA_DATABASE starts. The value may hold a
// password, so the error never repeats it.
func checkDatabase(v string) error {
	for _, start := range []string{"sqlite:", "postgres://", "postgresql://"} {
		if strings.HasPrefix(v, start) {
			return nil
		}
	}
	if strings.HasPrefix(strings.ToLower(v), "postgres") {
		return errors.New("CADENZA_DATABASE starts wrong: a Postgres address starts with postgres:// in small letters, with a colon and two slashes")
	}
	return errors.New("CADENZA_DATABASE must start with sqlite: or postgres://")
}

// InContainer tells the config the server runs in a container (Docker,
// Podman). Its network interfaces are then the container's own, which no
// phone or browser reaches: they are not shown as addresses, and LAN
// discovery stays off unless CADENZA_DISCOVERY=on says the container shares
// the host's network.
func (c *Config) InContainer() {
	c.container = true
	if !c.discoverySet {
		c.Discovery = false
	}
}

// Secure reports whether the public URL is HTTPS (cookies get the Secure flag).
func (c Config) Secure() bool {
	scheme, _, ok := strings.Cut(c.PublicURL, "://")
	return ok && strings.EqualFold(scheme, "https")
}

// BlobDir is where files are kept on local disk in trial mode; empty when
// they are in S3.
func (c Config) BlobDir() string {
	if !c.Trial() {
		return ""
	}
	return filepath.Join(c.DataDir, "blobs")
}

// Trial reports whether files are kept on local disk instead of S3.
func (c Config) Trial() bool { return c.S3.Bucket == "" }

// validateOps checks the settings for running the server: metrics and logs.
func (c Config) validateOps() error {
	if c.MetricsToken != "" && len(c.MetricsToken) < minMetricsToken {
		return fmt.Errorf("CADENZA_METRICS_TOKEN must be at least %d characters (for example: openssl rand -hex 32)", minMetricsToken)
	}
	if c.LogFormat != "text" && c.LogFormat != "json" {
		return fmt.Errorf("CADENZA_LOG_FORMAT must be text or json")
	}
	_, err := c.logLevel()
	return err
}

// Logger is the server's structured log on w, in the configured format and
// level.
func (c Config) Logger(w io.Writer) *slog.Logger {
	level, _ := c.logLevel() // checked by LoadConfig
	if c.LogFormat == "json" {
		return observe.Log(slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})))
	}
	return observe.Log(slog.New(newTextLog(w, level)))
}

func (c Config) logLevel() (slog.Level, error) {
	var l slog.Level
	if err := l.UnmarshalText([]byte(c.LogLevel)); err != nil {
		return l, fmt.Errorf("CADENZA_LOG_LEVEL must be debug, info, warn or error")
	}
	return l, nil
}

// parseLockWait reads CADENZA_DATABASE_LOCK_WAIT: a duration such as 3m, or 0.
func parseLockWait(v string) (time.Duration, error) {
	if v == "0" {
		return 0, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 || d > time.Hour {
		return 0, fmt.Errorf("CADENZA_DATABASE_LOCK_WAIT %q must be a duration such as 3m (at most 1h), or 0", v)
	}
	return d, nil
}

// defaultAddresses fills what CADENZA_ADDR and CADENZA_PUBLIC_URL leave unset:
// the port comes later from the data folder (ResolveListen), and the public
// URL is this computer at that port, or the one address the server listens on.
func (c *Config) defaultAddresses() {
	c.autoAddr = c.Addr == ""
	if c.PublicURL != "" {
		return
	}
	c.PublicURL, c.autoURL = "http://localhost", true
	if !c.autoAddr {
		if _, port, err := net.SplitHostPort(c.Addr); err == nil {
			c.PublicURL = "http://" + net.JoinHostPort(orLocalhost(c.onlyHost()), port)
		}
	}
}

// phoneApps are the phone apps this server's links open directly.
func phoneApps(get func(string) string) linksdomain.Apps {
	return linksdomain.Apps{AndroidPackage: get("CADENZA_ANDROID_APP_ID"), AndroidCerts: splitList(get("CADENZA_ANDROID_CERT_SHA256")),
		AppleAppID: get("CADENZA_APPLE_APP_ID")}
}

// UnusedFiles reports the stored files nothing uses, reading the configured
// database and file storage without changing them.
func (c Config) UnusedFiles(ctx context.Context, now time.Time) (files.LeftoverReport, error) {
	return infrastructure.UnusedFiles(ctx, infrastructureSettings(c, ""), now)
}

// s3Config is the object storage for uploaded files.
func s3Config(get func(string) string) S3Config {
	return S3Config{Endpoint: get("CADENZA_S3_ENDPOINT"), PublicEndpoint: get("CADENZA_S3_PUBLIC_ENDPOINT"),
		Region: get("CADENZA_S3_REGION"), Bucket: get("CADENZA_S3_BUCKET"),
		AccessKey: get("CADENZA_S3_ACCESS_KEY"), SecretKey: get("CADENZA_S3_SECRET_KEY"),
		Checksum: get("CADENZA_S3_CHECKSUM"), SetCORS: get("CADENZA_S3_CORS") == "1"}
}

// webSources is WebSources in the mode the server runs in now, which a stored
// setting can make Public: only one that was set stays on there.
func (c Config) webSources(public bool) bool { return c.WebSources && (c.webSourcesSet || !public) }
