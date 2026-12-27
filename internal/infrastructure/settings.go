package infrastructure

import "time"

// Settings are the parts of the server's configuration the infrastructure
// needs; the composition root fills them from the environment.
type Settings struct {
	SecretKey, NextKey []byte
	AutoKey, Renew     string
	// Version is this server's release, sent to share hosts it calls.
	Version string
	// InstallMethod is how the server was installed, sent with the daily
	// update check: compose, homebrew, binary or unknown.
	InstallMethod string
	Database      string // "sqlite:<path>" or "postgres://…"
	// DatabaseLockWait is how long opening Postgres waits for a writer lock
	// another session holds.
	DatabaseLockWait time.Duration
	PublicURL        string
	// WebURL is where people open the web app: PublicURL unless the web app
	// has its own origin (split mode). Passkeys belong to its host.
	WebURL string
	// Addr is the listen address (CADENZA_ADDR), used for announced LAN URLs.
	Addr string
	// Discovery advertises this server on the local network (CADENZA_DISCOVERY).
	Discovery bool
	// ServerName is the display name announced on the local network.
	ServerName string
	// Mode is local or public, announced on the local network.
	Mode string
	// BlobDir is where files are kept on disk in trial mode; empty with S3.
	BlobDir string
	S3      S3Settings

	VAPIDSubject      string
	ExpoEnabled       bool
	ExpoAccessToken   string
	FCMServiceAccount string // path to a Firebase service account JSON file
	// PushRelay is the push relay for the official apps; empty when off.
	PushRelay string
	// WebPushServices are the push services browsers' subscriptions may
	// point at; nil means webpush.DefaultServices.
	WebPushServices []string

	SMTPURL  string
	SMTPFrom string
	// TurnstileSiteKey and TurnstileSecret turn on the human check of the
	// web app's public forms; both or it is off.
	TurnstileSiteKey string
	TurnstileSecret  string

	SSOAllowHTTP bool
	// SSOAllowLoopback lets an SSO provider be on this computer, for tests
	// and trials with every server on one machine; never in production.
	SSOAllowLoopback bool
	// ShareHostsLoopback lets share hosts be on this computer, for tests
	// and trials with every server on one machine; never in production.
	ShareHostsLoopback bool
}

// S3Settings name any S3-compatible store; an empty Bucket means trial mode.
type S3Settings struct {
	Endpoint       string
	PublicEndpoint string
	Region         string
	Bucket         string
	AccessKey      string
	SecretKey      string
	Checksum       string
	// CORSOrigins, when set, are the browser origins the server writes into
	// the bucket's CORS rule at start; nil leaves the bucket's rules alone.
	CORSOrigins []string
}
