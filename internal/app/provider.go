package app

import (
	"cmp"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/wire"

	"github.com/mutex-solutions/cadenza/internal/adapters"
	"github.com/mutex-solutions/cadenza/internal/infrastructure"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Version is the server's release, told to clients.
type Version string

// ProviderSet turns the configuration into each layer's settings and
// assembles the server.
var ProviderSet = wire.NewSet(
	infrastructureSettings,
	usecaseSettings,
	adapterSettings,
	consoleKey,
	wire.Struct(new(parts), "*"),
	assemble,
)

func infrastructureSettings(c Config, v Version) infrastructure.Settings {
	return infrastructure.Settings{SecretKey: c.secretKey, AutoKey: c.autoKey, Version: string(v), InstallMethod: c.InstallMethod, Database: c.Database, DatabaseLockWait: c.DatabaseLockWait, PublicURL: c.PublicURL, WebURL: c.Hosted.WebURL, Addr: c.Addr,
		Discovery: c.Discovery, ServerName: discoveryName(), Mode: c.mode(), BlobDir: c.BlobDir(),
		S3: infrastructure.S3Settings{Endpoint: c.S3.Endpoint, PublicEndpoint: c.S3.PublicEndpoint, Region: c.S3.Region,
			Bucket: c.S3.Bucket, AccessKey: c.S3.AccessKey, SecretKey: c.S3.SecretKey, Checksum: c.S3.Checksum,
			CORSOrigins: c.bucketCORSOrigins()},
		VAPIDSubject: c.VAPIDSubject, ExpoEnabled: c.ExpoEnabled, ExpoAccessToken: c.ExpoAccessToken,
		FCMServiceAccount: c.FCMServiceAccount, PushRelay: c.PushRelay, WebPushServices: c.WebPushServices, SMTPURL: c.Accounts.SMTPURL, SMTPFrom: c.Accounts.SMTPFrom,
		TurnstileSiteKey: c.Accounts.TurnstileSiteKey, TurnstileSecret: c.Accounts.TurnstileSecret,
		SSOAllowHTTP: c.SSOAllowHTTP, SSOAllowLoopback: c.SSOAllowLoopback, ShareHostsLoopback: c.ShareHostsLoopback}
}

// maxDiscoveryNameBytes stays below discovery's 128-byte announce field limit.
const maxDiscoveryNameBytes = 120

// discoveryName is the display name LAN peers see: the computer's host name,
// or the product name when it cannot be read.
func discoveryName() string {
	host, err := os.Hostname()
	return discoveryNameFrom(host, err)
}

func discoveryNameFrom(host string, err error) string {
	if err != nil || strings.TrimSpace(host) == "" {
		return "Cadenza"
	}
	name := strings.TrimSpace(host)
	if len(name) <= maxDiscoveryNameBytes {
		return name
	}
	cut := maxDiscoveryNameBytes
	for cut > 0 && !utf8.RuneStart(name[cut]) {
		cut--
	}
	return name[:cut]
}

func usecaseSettings(c Config) usecase.Settings {
	return usecase.Settings{HomePassword: c.HomePassword, HomePasswordBlocked: !c.homePasswordAllowed(),
		Account: c.accountConfig(), PublicURL: c.PublicURL, WebURL: c.Hosted.WebURL,
		PublicHost: c.publicHost(), Hosts: c.Hosts(), TermsVersion: c.Hosted.Legal.TermsVersion, Contact: c.Hosted.Legal.SupportURL, SSOAllowHTTP: c.SSOAllowHTTP,
		ShareHostsLoopback: c.ShareHostsLoopback, InviteDomains: c.InviteDomains, OwnerEmail: c.Accounts.OwnerEmail,
		OpenSignup: c.Accounts.OpenSignup, HostedOff: c.HostedOff,
		ReservedNames: c.Accounts.ReservedNames, OffersEverybody: c.Accounts.OffersEverybody}
}

func adapterSettings(c Config, v Version) adapters.Settings {
	return adapters.Settings{Version: string(v), MinCLIVersion: c.MinCLIVersion, MinAppVersion: c.MinAppVersion, Addresses: c.versionAddresses(listenIPs, time.Now), ServerName: discoveryName(),
		SecureCookies: c.Secure(), Mode: c.mode(), LegalLinks: c.Hosted.Legal, WebOrigins: c.WebOrigins(), TrustedProxies: c.TrustedProxies,
		WebSources: c.webSources, HostedOff: c.HostedOff, ShareHosts: c.Hosts(), PageOrigins: c.pageOrigins(), PushApps: c.PushRelay != "" || c.ExpoEnabled || c.FCMServiceAccount != "",
		StorageKind: c.storageKind(), AgentWritesPerMinute: c.AgentWritesPerMinute}
}

// storageKind names where files are kept, for admins.
func (c Config) storageKind() string {
	kind := "disk"
	if c.S3.Bucket != "" {
		kind = "S3"
	}
	if len(c.secretKey) == 0 && c.autoKey == "" {
		kind += " · Server secrets are not wrapped. Set CADENZA_SECRET_KEY."
	}
	return kind
}

// consoleKey makes a fresh console key and writes it to the data folder for
// `cadenza-server device`. It is written in both modes so switching to Local
// while serving still lets the server console approve devices.
func consoleKey(c Config) (usecase.ConsoleKey, error) {
	key := access.NewConsoleKey()
	if err := writeConsoleKey(c.DataDir, key); err != nil {
		return "", err
	}
	return usecase.ConsoleKey(key), nil
}

// accountConfig is the account context's view of the settings. Its default
// mode is the startup mode resolved from the environment and addresses.
func (c Config) accountConfig() account.Config {
	return account.Config{ModeEnv: c.Accounts.Mode, DefaultMode: c.mode(), PublicURL: c.PublicURL, UpdateCheck: c.UpdateCheck, UpdateCheckAsks: !account.UpdateCheckDefaultOn,
		PublicAddress: cmp.Or(c.publicAddress(), c.publicWebURL()), OpenSignup: c.Accounts.OpenSignup, FairUseOff: c.Accounts.FairUseOff, InvitesPerDay: c.Accounts.InvitesPerDay, ImportMaxBytes: min(c.Accounts.ImportMaxMB, account.MaxImportBytes>>20) << 20,
		DefaultQuota: account.Quota{MaxArtifacts: c.Accounts.QuotaItems, MaxBytes: c.Accounts.QuotaMB << 20}}
}
