package app

import "slices"

// EnvVar is one environment variable the server reads. LoadConfig
// takes each default from here, and cadenza-gen writes
// docs/reference/configuration.md from the list, so the reference cannot
// drift from the code.
type EnvVar struct {
	Name string
	// Default is the value LoadConfig uses when the variable is unset or
	// blank; empty means none, or a default the code computes (see Shown).
	Default string
	// Shown is how the reference shows the default when Default alone would
	// mislead: a computed or derived value. Empty shows Default.
	Shown string
	// Mode is where the setting matters: InAnyMode, InLocalMode or InPublicMode.
	Mode string
	// Group is the reference's section for the variable.
	Group string
	// About says what the variable does, in Markdown.
	About string
	// Hidden keeps a switch for unfinished work out of the reference.
	Hidden bool
}

// Words lists the choices for a switch in the configuration reference.
func (v EnvVar) Words() []string {
	if slices.Contains(onlyOne, v.Name) {
		return []string{"1"}
	}
	switch v.Name {
	case "CADENZA_HOME_PASSWORD", "CADENZA_WEB_SOURCES", "CADENZA_DISCOVERY", "CADENZA_FAIR_USE", "CADENZA_HOSTED":
		return append(SwitchWords(true), SwitchWords(false)...)
	case "CADENZA_UPDATE_CHECK":
		return []string{"on", "off", "log"}
	}
	return nil
}

// Where a setting matters.
const (
	InAnyMode    = "Both"
	InLocalMode  = "Local"
	InPublicMode = "Public"
)

// The reference's sections, in order.
const (
	GroupServer   = "Server and mode"
	GroupStorage  = "Database and files"
	GroupPush     = "Notifications"
	GroupAccounts = "Accounts and email"
	GroupSignIn   = "Sign-in and sharing"
	GroupHosted   = "Web address, links and legal"
	GroupApps     = "Phone apps and clients"
	GroupOps      = "Proxies, logs and metrics"
)

// EnvVars is every variable LoadConfig reads, in the order the reference
// lists them. A test fails when the code reads a CADENZA_* variable that is
// not here.
var EnvVars = []EnvVar{
	{Name: "CADENZA_PUBLIC_URL", Shown: "`http://localhost:<port>`", Mode: InAnyMode, Group: GroupServer,
		About: "The address phones, browsers and agents use to reach the server. Links and cookies depend on it; `https://` turns on secure cookies. " +
			"A server in a container can't see the computer's address, so set it there: `http://<this computer's address>:<published port>`. " +
			"The start-up log and the QR code then show it."},
	{Name: "CADENZA_ADDR", Shown: "a free port, picked once and saved", Mode: InAnyMode, Group: GroupServer,
		About: "The address and port the server listens on, e.g. `:8080`. Unset, the first start picks a free port between 20000 and 32767 " +
			"and saves it in the data folder (`server.json`), and later starts reuse it; if it's taken, the server picks a new one and logs it. " +
			"The port speaks plain HTTP: behind an HTTPS proxy on the same computer, use `127.0.0.1:8080`, so nobody goes around the proxy."},
	{Name: "CADENZA_MODE", Shown: "stored setting, else from the addresses", Mode: InAnyMode, Group: GroupServer,
		About: "`local` or `public`. When set it wins and locks **Settings → Server admin → Server**. Unset, the mode stored in Settings applies; " +
			"without one, a server whose URL and listen address are private starts in Local mode and any other in Public mode. " +
			"`local` refuses to start with a public URL or listen address, and warns about a public `CADENZA_WEB_URL`."},
	{Name: "CADENZA_HOME_PASSWORD", Shown: "stored setting, otherwise `off`", Mode: InLocalMode, Group: GroupServer,
		About: "`on` or `off` overrides Settings → Server → Security. Allow the owner password from private addresses, including Docker. Only turn this on if the internet cannot reach the server, even through a tunnel or proxy. Without HTTPS others on the network could read the password. Both server and web URLs must use a private IP, localhost or a `.local` name."},
	{Name: "CADENZA_WEB_SOURCES", Shown: "`on` in Local mode, `off` in Public mode", Mode: InAnyMode, Group: GroupServer,
		About: "`on` or `off`. Whether this server's own web app offers **Add server**, to show other Cadenza servers next to this one " +
			"(`web_sources` in `/api/v1/version`). Unset, it is off whenever the server runs in Public mode, also when that was chosen in Settings. Other apps, and other servers' web apps, can add this server either way."},
	{Name: "CADENZA_DISCOVERY", Shown: "`on` in Local mode, `off` in Public mode and in a container", Mode: InAnyMode, Group: GroupServer,
		About: "`on` or `off`. Answers the apps' probes on the local network and announces the server's name, mode, private LAN address, " +
			"id and version on UDP multicast `239.255.77.77:53320`. Never content, secrets or pairing codes. Follows the mode the server started in. " +
			"Off in a container, whose own addresses phones can't reach; `on` there says the container shares the host's network (`--network host`)."},

	{Name: "CADENZA_DATA_DIR", Default: "./data", Mode: InAnyMode, Group: GroupStorage,
		About: "Local files: the SQLite database, the console key and, without S3, uploaded files."},
	{Name: "CADENZA_SECRET_KEY", Mode: InAnyMode, Group: GroupStorage,
		About: "Wrap stored server secrets with 32 random bytes or 64 hexadecimal digits. Keep the key separately from backups."},
	{Name: "CADENZA_SECRET_KEY_FILE", Mode: InAnyMode, Group: GroupStorage,
		About: "Read the wrapping key from this file instead of `CADENZA_SECRET_KEY`."},
	{Name: "CADENZA_AUTO_SECRET_KEY", Mode: InAnyMode, Group: GroupStorage,
		About: "With `1`, create and use `secret.key` in the data folder unless a key is supplied. Creates it only together with a new SQLite database in that folder; an existing server and one with Postgres need a key from you. Docker and new installations with `install-server.sh` set this."},
	{Name: "CADENZA_DATABASE", Shown: "`sqlite:$CADENZA_DATA_DIR/cadenza.db`", Mode: InAnyMode, Group: GroupStorage,
		About: "`sqlite:<path>`, or a `postgres://` URL with the user, password, host and database. Use Postgres for a team server. " +
			"Cadenza adds TCP keepalives (`tcp_keepalives_idle=30`, `tcp_keepalives_interval=10`, `tcp_keepalives_count=6`, " +
			"`tcp_user_timeout=60000`), `application_name=cadenza-server` and `jit=off` unless the URL sets them."},
	{Name: "CADENZA_DATABASE_LOCK_WAIT", Default: "3m", Mode: InAnyMode, Group: GroupStorage,
		About: "Postgres only. How long a starting server waits while another session holds the database's writer lock, " +
			"such as the session of a server that just died and that Postgres has not ended yet. `0` refuses at once."},
	{Name: "CADENZA_S3_BUCKET", Shown: "empty: files on local disk", Mode: InAnyMode, Group: GroupStorage,
		About: "Turns on S3 for uploaded files. Requires the access and secret keys. Use a separate bucket for each server, even for a test restore. Each server checks only its own database and can delete files another server still uses."},
	{Name: "CADENZA_S3_ENDPOINT", Shown: "AWS", Mode: InAnyMode, Group: GroupStorage,
		About: "The store's address as the server reaches it, for any S3-compatible store."},
	{Name: "CADENZA_S3_PUBLIC_ENDPOINT", Shown: "`CADENZA_S3_ENDPOINT`", Mode: InAnyMode, Group: GroupStorage,
		About: "The store's address as phones and agents reach it, used in signed upload and download links."},
	{Name: "CADENZA_S3_REGION", Default: "us-east-1", Mode: InAnyMode, Group: GroupStorage,
		About: "The bucket's region."},
	{Name: "CADENZA_S3_ACCESS_KEY", Mode: InAnyMode, Group: GroupStorage,
		About: "The access key. Required with `CADENZA_S3_BUCKET`."},
	{Name: "CADENZA_S3_SECRET_KEY", Mode: InAnyMode, Group: GroupStorage,
		About: "The secret key. Required with `CADENZA_S3_BUCKET`."},
	{Name: "CADENZA_S3_CHECKSUM", Default: "sha256", Mode: InAnyMode, Group: GroupStorage,
		About: "`sha256` or `none`. Use `none` for stores that reject checksum headers, such as Backblaze B2. With `none` every upload goes under `staged/` first: the server reads it back, checks its hash and stores the file itself. " +
			"Meanwhile it waits in the temporary folder (`TMPDIR`), two uploads at a time: allow room there for two of the largest files, 500 MB each. " +
			"A lifecycle rule that expires `staged/` after a day cleans up uploads never confirmed."},
	{Name: "CADENZA_S3_CORS", Mode: InAnyMode, Group: GroupStorage,
		About: "`1` makes the server replace the bucket's CORS rules at each start with one that lets the web app's origins (`CADENZA_PUBLIC_URL`, `CADENZA_WEB_URL`, `CADENZA_CORS_ORIGINS`) upload and download through signed links. Browsers reach the store directly, so a bucket without such a rule refuses uploads from the web app. The Docker Compose stacks with RustFS set it; leave it unset when you manage the bucket's CORS rules yourself."},

	{Name: "CADENZA_VAPID_SUBJECT", Default: "mailto:admin@localhost", Mode: InAnyMode, Group: GroupPush,
		About: "Your contact address for browser push services."},
	{Name: "CADENZA_WEBPUSH_SERVICES", Shown: "the browsers' own services", Mode: InAnyMode, Group: GroupPush,
		About: "Comma-separated hosts a browser's push subscription may point at; each also allows its subdomains. " +
			"Unset allows the services of Chrome, Chromium, Firefox, Safari and Edge."},
	{Name: "CADENZA_PUSH_RELAY", Default: DefaultPushRelay, Mode: InAnyMode, Group: GroupPush,
		About: "The push relay for the official iOS and Android apps. It carries a kind, an id and a count, and a title and body unless the owner chose \"No names\"; never the work. " +
			"`off` turns it off. The official apps use only the default relay and ignore any other address; " +
			"another relay works only with an app build made for it."},
	{Name: "CADENZA_EXPO", Mode: InAnyMode, Group: GroupPush,
		About: "`1` sends notifications to your own Android build through Expo. The app prefers the relay while the server offers " +
			"one, so set `CADENZA_PUSH_RELAY=off` too."},
	{Name: "CADENZA_EXPO_ACCESS_TOKEN", Mode: InAnyMode, Group: GroupPush,
		About: "Your own Expo access token. Setting it also turns on Expo."},
	{Name: "CADENZA_FCM_SERVICE_ACCOUNT_FILE", Mode: InAnyMode, Group: GroupPush,
		About: "Path to your own Firebase service account JSON, to send to your own Android build directly through FCM. " +
			"The app prefers the relay while the server offers one, so set `CADENZA_PUSH_RELAY=off` too."},

	{Name: "CADENZA_SMTP_URL", Shown: "empty: no email", Mode: InPublicMode, Group: GroupAccounts,
		About: "The mail server for sign-in codes, email checks and invites: an `smtp://` URL (STARTTLS, port 587) or an " +
			"`smtps://` URL (TLS, port 465), with the user and password. A relay on another computer must offer STARTTLS " +
			"(or use `smtps://`): plain unencrypted `smtp://` works only to a relay on this computer, and otherwise no email " +
			"goes out (the log, `/healthz` and the admin status say email is failing)."},
	{Name: "CADENZA_SMTP_FROM", Mode: InPublicMode, Group: GroupAccounts,
		About: "The sender of those emails, such as `Cadenza <cadenza@example.com>`. Required with `CADENZA_SMTP_URL`."},
	{Name: "CADENZA_OWNER_EMAIL", Shown: "empty: the setup token", Mode: InAnyMode, Group: GroupAccounts,
		About: "The owner's address. No setup token is made or logged. In Public mode there is no setup at all: the server " +
			"works from the start (invite-only), and this address becomes the owner the first time it signs in with a code emailed " +
			"to it (or the email's link), accepting the terms then when the server has them; a reset database needs nobody to act. " +
			"In Local mode first-run setup is locked to it: only someone who enters the code emailed to it on the setup page (or " +
			"opens its link in that browser) can become the owner. Any other address gets the same answer and no email. That owner " +
			"has no password: it signs in with a code emailed to the address, or a passkey. Requires `CADENZA_SMTP_URL`. Once an " +
			"owner exists it has no effect."},
	{Name: "CADENZA_TURNSTILE_SITE_KEY", Shown: "empty: no Turnstile", Mode: InPublicMode, Group: GroupAccounts,
		About: "Optional. The public site key of a Cloudflare Turnstile widget for the web app's host. With " +
			"`CADENZA_TURNSTILE_SECRET`, the web app's public forms (asking for a sign-in code, owner setup, reporting " +
			"content, sending a counter-notice, accepting an invite) need Turnstile's check that a person sent them. Never the API's signed-in calls, " +
			"agents, the CLI, MCP or the phone app, which has stricter limits instead. Off in Local mode. When Cloudflare " +
			"can't be reached, those forms are refused with a retryable error. With the web app on its own origin " +
			"(`CADENZA_WEB_URL`), give the web image (`cadenza-web`) or the Pages build the same site key too, or its " +
			"security policy blocks the widget."},
	{Name: "CADENZA_TURNSTILE_SECRET", Shown: "empty: no Turnstile", Mode: InPublicMode, Group: GroupAccounts,
		About: "Optional. The Turnstile widget's secret key; required with `CADENZA_TURNSTILE_SITE_KEY`. Cloudflare's " +
			"test keys (secret `1x0000000000000000000000000000000AA`) work for staging: their answers carry no hostname or " +
			"action, so only success is checked, and the server logs a warning that the check proves nothing."},
	{Name: "CADENZA_FAIR_USE", Default: "on", Shown: "`on`", Mode: InPublicMode, Group: GroupAccounts,
		About: "Set to `off` only on a trusted internal server to remove the limits on invitations, copies and public pages, repeat send limits and the per-minute limits on comments and versions by invited people. This never disables limits on sign-in, codes, passwords, links or calls without sign-in. Storage, artifacts, streams and daily shared bytes are separate."},
	{Name: "CADENZA_QUOTA_ARTIFACTS", Default: "0", Shown: "`0`: no limit", Mode: InPublicMode, Group: GroupAccounts,
		About: "The default number of artifacts per account. Admins can change it for one account."},
	{Name: "CADENZA_QUOTA_MB", Default: "0", Shown: "`0`: no limit", Mode: InPublicMode, Group: GroupAccounts,
		About: "The default stored megabytes per account. It counts each file that an artifact, a draft, a version or a template needs, once, and the text of artifacts opened from `.cadenza` files, until they are deleted for good. Files that nothing needs any more are kept and have a limit of their own, of the same size. Templates and blocks, with all their versions, only hold back new templates and blocks. Admins can change it for one account."},
	{Name: "CADENZA_IMPORT_MAX_MB", Default: "0", Shown: "`0`: 4096", Mode: InAnyMode, Group: GroupAccounts,
		About: "The largest export an account may import, in megabytes. An import is also held to the account's free storage " +
			"plus room for its tables, and its upload waits in the temporary folder (`TMPDIR`) while it is checked: " +
			"allow room for two exports of this size, since two imports may run at once. With S3 storage over HTTP, " +
			"also allow room for two unpacked attachments per server, shared by imports and opening `.cadenza` files."},
	{Name: "CADENZA_SIGNUP", Default: "invite", Mode: InPublicMode, Group: GroupAccounts,
		About: "`invite` or `open`. With `invite` only invited people get accounts. With `open` anyone can make one: any address that " +
			"asks for a sign-in code gets one, and the account is made once the code or the email's link is used, accepting the terms " +
			"then when the server has them. The answer to asking for a code is the same whether or not the address has an account. " +
			"Turnstile, the code limits and the default quotas apply; invites keep working. Shown as `signup` in `/api/v1/version`. " +
			"Requires `CADENZA_SMTP_URL`. Local mode ignores it."},
	{Name: "CADENZA_PEOPLE_FIELD", Shown: "`everybody`, or `known` with `CADENZA_SIGNUP=open`", Mode: InPublicMode, Group: GroupAccounts,
		About: "Whom the field for a person offers when somebody shares: `everybody` with an @name on this server, or `known`, only people " +
			"they already dealt with. It shows names and @names, never email addresses, and agents never get this list. A whole @name or " +
			"email typed by hand always works."},
	{Name: "CADENZA_RESERVED_NAMES", Mode: InPublicMode, Group: GroupAccounts,
		About: "@names nobody can choose on this server, comma-separated, such as `hr,it,acme`, with everything that looks like one of them. " +
			"Names like `admin`, `support` and `cadenza` are reserved already. Somebody who has one keeps it."},
	{Name: "CADENZA_INVITES_PER_DAY", Default: "0", Shown: "`0`: 20", Mode: InPublicMode, Group: GroupAccounts,
		About: "How many account invites each admin may send a day."},
	{Name: "CADENZA_INVITE_DOMAINS", Shown: "empty: any domain", Mode: InAnyMode, Group: GroupAccounts,
		About: "Comma-separated domains of the email addresses people may share with (**Share → Send a copy**, `cadenza share --to-person`). " +
			"Account invites are not limited by it."},

	{Name: "CADENZA_SSO_ALLOW_HTTP", Mode: InPublicMode, Group: GroupSignIn,
		About: "`1` accepts a company sign-in provider on plain `http://`, to try one on the same machine. Never in production."},
	{Name: "CADENZA_SSO_ALLOW_LOOPBACK", Mode: InPublicMode, Group: GroupSignIn,
		About: "`1` lets the company sign-in provider be on this computer, for tests and trials. " +
			"Providers are otherwise reached only on public addresses. Never in production."},
	{Name: "CADENZA_HOSTED", Shown: "on", Mode: InAnyMode, Group: GroupHosted,
		About: "`on` or `off`. `off` keeps this server away from Cadenza Hosted (cadenza.mutex.solutions). The server refuses to connect, publish, send or sync there, " +
			"and its web app and the phones connected to it don't offer it. Copies already there can still be removed. " +
			"Connecting other Public sources still works."},
	{Name: "CADENZA_SHARE_HOSTS_LOOPBACK", Mode: InAnyMode, Group: GroupSignIn,
		About: "`1` lets share hosts be on this computer, for tests and trials. " +
			"Share hosts are otherwise reached only on public addresses. Never in production."},

	{Name: "CADENZA_WEB_URL", Shown: "`CADENZA_PUBLIC_URL`", Mode: InAnyMode, Group: GroupHosted,
		About: "Where people open the web app. Another origin than the public URL serves the web app and the API on separate domains. " +
			"Both must be under one parent domain, such as `cadenza.example.com` and `cadenza-api.example.com`: on unrelated domains nobody can sign in, " +
			"and the server warns when it starts. " +
			"In Safari and on iPhones signing in works only when both lie below a real domain (`example.com`). " +
			"With home names (`.lan`, `.local`, `.internal`), use one name for both and let the proxy send `/api` to the server. " +
			"Passkeys belong to this host (their relying party ID), not to the API's or the parent domain's: changing it later makes every passkey unusable. " +
			"The server warns when it starts if this is a public address without HTTPS. " +
			"The links in sign-in emails open here; serve the phone apps' `/.well-known/` files from this host too."},
	{Name: "CADENZA_CORS_ORIGINS", Mode: InAnyMode, Group: GroupHosted,
		About: "More web origins allowed to call the API from a browser, comma-separated, such as preview deploys."},
	{Name: "CADENZA_TERMS_URL", Mode: InPublicMode, Group: GroupHosted,
		About: "Your terms of service. Set it with `CADENZA_TERMS_VERSION`; the owner accepts that version when setting the server up."},
	{Name: "CADENZA_TERMS_VERSION", Mode: InPublicMode, Group: GroupHosted,
		About: "The version of your terms the owner accepts at first-run setup and, with `CADENZA_SIGNUP=open`, each new account " +
			"at its first sign-in, recorded with the acceptance. Accounts made by invite or company sign-in aren't asked to accept it, " +
			"and changing it doesn't ask existing accounts again."},
	{Name: "CADENZA_PRIVACY_URL", Mode: InAnyMode, Group: GroupHosted,
		About: "Your privacy policy, linked from the apps."},
	{Name: "CADENZA_SUPPORT_URL", Mode: InAnyMode, Group: GroupHosted,
		About: "Where people get help: an `https://` or `mailto:` address. " +
			"Someone whose copyright notice the report form can't store any more is told to write there."},
	{Name: "CADENZA_SECURITY_CONTACT", Shown: "`CADENZA_SUPPORT_URL`", Mode: InAnyMode, Group: GroupHosted,
		About: "Where security problems are reported: an `https://` or `mailto:` address. " +
			"Serves `/.well-known/security.txt`; with neither set it answers 404."},
	{Name: "CADENZA_STATUS_URL", Mode: InAnyMode, Group: GroupHosted,
		About: "Your status page, linked from the apps."},

	{Name: "CADENZA_ANDROID_APP_ID", Mode: InAnyMode, Group: GroupApps,
		About: "The Android package that may open this server's links directly, such as `solutions.mutex.cadenza`. " +
			"With the next variable it serves `/.well-known/assetlinks.json`."},
	{Name: "CADENZA_ANDROID_CERT_SHA256", Mode: InAnyMode, Group: GroupApps,
		About: "Comma-separated SHA-256 fingerprints (`AA:BB:…`) of that app's signing certificates."},
	{Name: "CADENZA_APPLE_APP_ID", Mode: InAnyMode, Group: GroupApps,
		About: "`<team id>.<bundle id>` of the iOS app that may open this server's links. Serves `/.well-known/apple-app-site-association`."},
	{Name: "CADENZA_APP_IOS_URL", Mode: InAnyMode, Group: GroupApps,
		About: "Where iPhone readers of a public page get the app: its TestFlight or App Store link. " +
			"Shown as Get the app beside Open in Cadenza; empty hides it. Must start with `https://`."},
	{Name: "CADENZA_APP_ANDROID_URL", Default: DefaultAndroidAppURL, Mode: InAnyMode, Group: GroupApps,
		About: "Where Android readers of a public page get the app: its Google Play link, or the releases page. Must start with `https://`."},
	{Name: "CADENZA_MIN_CLI_VERSION", Default: DefaultMinCLIVersion, Mode: InAnyMode, Group: GroupApps,
		About: "The oldest `cadenza` CLI the server serves. Older ones are refused with the command that updates them."},
	{Name: "CADENZA_MIN_APP_VERSION", Default: DefaultMinAppVersion, Mode: InAnyMode, Group: GroupApps,
		About: "The oldest phone app the server serves. Older apps ask to be updated."},

	{Name: "CADENZA_TRUSTED_PROXIES", Shown: "empty: none", Mode: InAnyMode, Group: GroupOps,
		About: "Comma-separated addresses or CIDR ranges of your reverse proxies. Only their `X-Forwarded-For` is believed, " +
			"so rate limits and the security log see real clients. Leave it empty when nothing sits in front of the server."},
	{Name: "OTEL_EXPORTER_OTLP_ENDPOINT", Shown: "empty: tracing off", Mode: InAnyMode, Group: GroupOps, About: "Base URL of your OTLP HTTP collector. The server appends `/v1/traces`."},
	{Name: "OTEL_EXPORTER_OTLP_HEADERS", Mode: InAnyMode, Group: GroupOps, About: "Comma-separated collector headers, with percent-encoded values."},
	{Name: "OTEL_SERVICE_NAME", Default: "cadenza-server", Mode: InAnyMode, Group: GroupOps, About: "Service name in exported traces."},
	{Name: "OTEL_TRACES_SAMPLER", Default: "parentbased_always_on", Mode: InAnyMode, Group: GroupOps, About: "Trace sampling: `always_on`, `always_off` or `traceidratio`, optionally prefixed with `parentbased_`."},
	{Name: "OTEL_TRACES_SAMPLER_ARG", Default: "1", Mode: InAnyMode, Group: GroupOps, About: "Fraction of traces to keep with ratio sampling (0 to 1)."},
	{Name: "CADENZA_METRICS_TOKEN", Shown: "empty: `/metrics` off", Mode: InAnyMode, Group: GroupOps,
		About: "Turns on `/metrics` for scrapers that send it as a Bearer token. At least 16 characters."},
	{Name: "CADENZA_UPDATE_CHECK", Default: "on", Mode: InAnyMode, Group: GroupOps,
		About: "`on`, `off` or `log`. Once a day, after its first whole day of running, a release built with a key asks the Cadenza project for the newest version; " +
			"the project counts servers by it ([what is sent](https://github.com/mutex-solutions/cadenza/blob/main/docs/update-check.md)). " +
			"`off` sends nothing. It and `log` win over the switch in **Admin → Server**; `on` leaves the choice to it. `log` writes an example of the request to the log at each start and sends nothing. " +
			"Any other value is `off`."},
	{Name: "DO_NOT_TRACK", Mode: InAnyMode, Group: GroupOps,
		About: "`1` turns the update check off, whatever the other settings say."},
	{Name: "CADENZA_INSTALL_METHOD", Mode: InAnyMode, Group: GroupOps,
		About: "The Docker Compose stacks set it to `compose`, which the update check sends. Any other value is ignored."},
	{Name: "CADENZA_LOG_FORMAT", Default: "text", Mode: InAnyMode, Group: GroupOps,
		About: "`text` or `json` (one object per line, for log shippers)."},
	{Name: "CADENZA_LOG_LEVEL", Default: "info", Mode: InAnyMode, Group: GroupOps,
		About: "`debug`, `info`, `warn` or `error`."},
	{Name: agentKeysVar, Default: "off", Mode: InAnyMode, Group: GroupServer,
		About: "`on` lets people give an agent's program a password or key, for one use or for a time, without the agent being given it. " +
			"Needs an `https://` address in `CADENZA_PUBLIC_URL`; without one it stays off."},
}

// envDefault is the variable's default from EnvVars.
func envDefault(name string) string {
	for _, v := range EnvVars {
		if v.Name == name {
			return v.Default
		}
	}
	return ""
}
