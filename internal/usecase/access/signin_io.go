package access

import (
	"encoding/json"
)

// Sign-in methods, as recorded on a device and in the security log.
const (
	MethodPasskey  = "passkey"
	MethodEmail    = "email"
	MethodSSO      = "sso"
	MethodPassword = "password"
	MethodRecovery = "recovery"
	// MethodCode is a device another signed-in device approved by its code.
	// Only the security log says so: the device itself keeps the approver's
	// method, whose limits it shares.
	MethodCode = "code"
)

// SigninMethods is what the sign-in page offers on this server.
type SigninMethods struct {
	Passkey   bool `json:"passkey"`
	EmailLink bool `json:"email_link"`
	// EmailCode is true when the emailed sign-in has a 6-digit code an app
	// can ask for (email-link with app_key, then app-token's email_code).
	EmailCode bool `json:"email_code,omitempty"`
	Password  bool `json:"password"`
	// SSO is set when company SSO is on; SSOOnly hides everything else.
	SSO     *SSOButton `json:"sso,omitempty"`
	SSOOnly bool       `json:"sso_only,omitempty"`
}

// SSOButton is the "Continue with …" button.
type SSOButton struct {
	Name string `json:"name"`
}

// SigninOutput is a finished sign-in. Token is for apps that cannot use the
// cookie; browsers get the cookie and may ignore it.
type SigninOutput struct {
	Token   string `json:"token,omitempty"`
	Expires int64  `json:"expires,omitempty"`
	// SecondFactor is set instead of a token when the password was right but
	// a passkey is needed too: finish with passkey-login-finish.
	SecondFactor string `json:"second_factor,omitempty"`
	// NeedsPasskey asks the person to add a passkey (a banner): they signed
	// in without one.
	NeedsPasskey bool `json:"needs_passkey,omitempty"`
}

// CeremonyOutput starts a passkey ceremony: Options go to
// PublicKeyCredential.parseCreationOptionsFromJSON or parseRequestOptionsFromJSON.
type CeremonyOutput struct {
	CeremonyID string          `json:"ceremony_id"`
	Options    json.RawMessage `json:"options"`
}

// CeremonyInput finishes a passkey ceremony with the browser's answer
// (PublicKeyCredential.toJSON()).
type CeremonyInput struct {
	CeremonyID string          `json:"ceremony_id"`
	Response   json.RawMessage `json:"response"`
}

// PasskeyAdded is a new passkey, with recovery codes when it is the first.
type PasskeyAdded struct {
	Passkey       PasskeyView `json:"passkey"`
	RecoveryCodes []string    `json:"recovery_codes,omitempty"`
}

// PasskeyView is a passkey as listed.
type PasskeyView struct {
	Legacy     bool   `json:"legacy,omitempty"` // registered before user verification was required
	ID         string `json:"id"`
	Name       string `json:"name"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt int64  `json:"last_used_at,omitempty"`
	Synced     bool   `json:"synced"` // backed up by the device's passkey provider
}

// PasskeyList is every passkey of the signed-in account.
type PasskeyList struct {
	OldRecoveryCodes bool          `json:"old_recovery_codes,omitempty"`
	Passkeys         []PasskeyView `json:"passkeys"`
	// SSO is the company sign-in of this server; left out while it is off.
	SSO *CompanyAccount `json:"sso,omitempty"`
}

// CompanyAccount says whether the account has a company account connected, and
// what the server calls it.
type CompanyAccount struct {
	Name      string `json:"name"`
	Connected bool   `json:"connected"`
}

// RecoveryCodes are shown once; each works once.
type RecoveryCodes struct {
	Codes []string `json:"codes"`
}

// SSOStartInput begins a company SSO sign-in.
type SSOStartInput struct {
	// Return is a path on this server to come back to, e.g. "/settings".
	Return string `json:"return,omitempty"`
}

// SSOStartOutput is where the browser goes next.
type SSOStartOutput struct {
	URL string `json:"url"`
}

// SigninDevice is a browser or phone where the person is signed in.
type SigninDevice struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"` // browser or app
	Where      string `json:"where,omitempty"`
	Method     string `json:"method"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt int64  `json:"last_used_at"`
	Current    bool   `json:"current,omitempty"`
	// ApprovedBy names the device that approved this one by its code; ""
	// for a device someone signed in on.
	ApprovedBy string `json:"approved_by,omitempty"`
	// EndRefused is true when the caller can't sign this one out.
	EndRefused bool `json:"end_refused,omitempty"`
}

// SigninDeviceList is every signed-in device of the account.
type SigninDeviceList struct {
	Devices []SigninDevice `json:"devices"`
	// EndOthersRefused is true when the caller can't sign out everywhere else.
	EndOthersRefused bool `json:"end_others_refused,omitempty"`
}

// SecurityEntryView is one line of the security log.
type SecurityEntryView struct {
	ID     string `json:"id"`
	At     int64  `json:"at"`
	Kind   string `json:"kind"`
	Method string `json:"method,omitempty"`
	Device string `json:"device,omitempty"`
	Where  string `json:"where,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// Security log kinds.
const (
	LogSignin          = "signin"
	LogSigninFailed    = "signin_failed"
	LogSignout         = "signout"
	LogDeviceEnded     = "device_ended"
	LogPasswordReset   = "password_reset"
	LogPasskeyAdded    = "passkey_added"
	LogPasskeyRemoved  = "passkey_removed"
	LogRecoveryNew     = "recovery_codes_new"
	LogRecoveryUsed    = "recovery_code_used"
	LogSettingsChanged = "settings_changed"
	LogTokenReuse      = "token_reuse"
	LogEmailChanged    = "email_changed"
	LogEmailCodeSent   = "email_code_sent"
	LogEmailCodeLocked = "email_code_locked"
	LogHandleRemoved   = "handle_removed" // an admin took the @name away
)

// SecurityLog is the newest entries first.
type SecurityLog struct {
	Entries []SecurityEntryView `json:"entries"`
}

// SigninSettings are the server's sign-in choices.
type SigninSettings struct {
	// HomePassword is present only in Local mode. Only the change endpoint can write it.
	HomePassword        *bool            `json:"home_password,omitempty"`
	HomePasswordLocked  bool             `json:"home_password_locked,omitempty"`
	HomePasswordBlocked bool             `json:"home_password_blocked,omitempty"`
	Passkey             bool             `json:"passkey"`
	EmailLink           bool             `json:"email_link"`
	Password            bool             `json:"password"`
	SSO                 *SSOSettingsView `json:"sso,omitempty"`
	// MailReady is false when the server has no way to send email.
	MailReady bool `json:"mail_ready"`
	// RedirectURI is what to register with the SSO provider.
	RedirectURI string `json:"redirect_uri"`
	// OwnerPassword is true when the owner has a password. An owner set up
	// by email has none: Password then lets nobody in until one is set on
	// the server with `cadenza-server owner reset-password`. Read-only.
	OwnerPassword bool `json:"owner_password"`
	// OwnerPasswordOnly is true while the owner, made with a password (v0.1
	// or the setup token), has no passkey: its password alone still signs
	// in, whatever Password says, until it adds one. Read-only.
	OwnerPasswordOnly bool `json:"owner_password_only,omitempty"`
}

// SigninSettingsChange changes only the sign-in choices it names.
type SigninSettingsChange struct {
	Passkey   *bool
	EmailLink *bool
	Password  *bool
	SSO       *SSOSettingsView // all of company SSO
	SSOChange *SSOSettingsChange
}

// SSOSettingsChange changes only the parts of company SSO it names. ClientID
// and ClientSecret belong to their Issuer: another issuer needs both.
type SSOSettingsChange struct {
	On           *bool
	Name         *string
	Issuer       *string
	ClientID     *string
	ClientSecret *string // an empty one keeps the stored secret
	Domains      *[]string
	Group        *string
	AdminGroup   *string
	Only         *bool
}

// SSOSettingsView configures company SSO. ClientSecret is write-only: it is never
// returned; an empty one on save keeps the stored secret while Issuer stays.
type SSOSettingsView struct {
	On           bool     `json:"on"`
	Name         string   `json:"name"`
	Issuer       string   `json:"issuer"`
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret,omitempty"`
	Domains      []string `json:"domains,omitempty"`
	Group        string   `json:"group,omitempty"`       // required to join, if set
	AdminGroup   string   `json:"admin_group,omitempty"` // members are admins
	Only         bool     `json:"only,omitempty"`
}

// AppCodeInput asks for a one-time code for the app that opened this
// sign-in: Challenge is base64url(SHA-256(the app's verifier)).
type AppCodeInput struct {
	Challenge string `json:"challenge"`
	Redirect  string `json:"redirect"`
}

// AppCodeOutput is where the browser goes to hand the code to the app.
type AppCodeOutput struct {
	URL string `json:"url"`
}

// AppTokenInput exchanges a one-time code (grant authorization_code, with
// the verifier), signs in with an emailed code (grant email_code, with the
// attempt email-link returned to the app), or renews (grant refresh_token).
type AppTokenInput struct {
	Grant   string `json:"grant"`
	Code    string `json:"code,omitempty"`
	Attempt string `json:"attempt,omitempty"`
	// AppKey is the key the app asked for the emailed code with (email_code).
	AppKey       string `json:"app_key,omitempty"`
	Verifier     string `json:"verifier,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	DeviceName   string `json:"device_name,omitempty"`
}

// App token grants.
const (
	GrantCode      = "authorization_code"
	GrantRefresh   = "refresh_token"
	GrantEmailCode = "email_code"
)

// EmailCodeSent answers a request for an emailed code, the same whether or
// not the address gets an email. The code works only with Attempt, which
// only this client holds; Expires is when both stop working (ms), and
// ResendIn how many seconds to wait before offering to send another.
type EmailCodeSent struct {
	Attempt  string `json:"attempt"`
	Expires  int64  `json:"expires"`
	ResendIn int    `json:"resend_in"`
}

// AppTokenOutput is a short access token and the refresh token that replaces
// the one just used.
type AppTokenOutput struct {
	AccessToken  string `json:"access_token"`
	Expires      int64  `json:"expires"`
	ExpiresIn    int    `json:"expires_in,omitempty"` // seconds
	RefreshToken string `json:"refresh_token"`
}
