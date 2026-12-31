package spec

// PairStartInput begins pairing a machine. No credentials needed.
type PairStartInput struct {
	Hostname string `json:"hostname"` // suggested name, the owner can change it
}

// PairStartOutput is the answer to starting a pairing: the code to show the owner.
type PairStartOutput struct {
	PairID  string `json:"pair_id"`
	Code    string `json:"code"`   // shown to the user, typed into the app, e.g. "KQ7-4XM"
	Secret  string `json:"secret"` // proves this caller started the pairing; never shown
	Expires int64  `json:"expires"`
}

// PairPollInput is sent by the machine until the owner approves.
type PairPollInput struct {
	Secret string `json:"secret"`
}

// Pairing statuses.
const (
	PairPending  = "pending"
	PairApproved = "approved"
	PairExpired  = "expired"
)

// PairPollOutput is the state of a pairing the machine is waiting on.
type PairPollOutput struct {
	Status      string `json:"status"`
	MachineID   string `json:"machine_id,omitempty"`
	MachineName string `json:"machine_name,omitempty"`
	// MachineKey is returned exactly once, on the first poll after approval.
	MachineKey string `json:"machine_key,omitempty"`
}

// PairApproveInput is sent by the owner from the app.
type PairApproveInput struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// PairApproveOutput is the machine the owner just approved.
type PairApproveOutput struct {
	MachineID string `json:"machine_id"`
	Name      string `json:"name"`
}

// PendingPairing is a machine waiting for the owner to approve its pairing.
type PendingPairing struct {
	ID        string `json:"id"`
	Code      string `json:"code"` // e.g. "KQ7-4XM"; only over this signed-in call
	Name      string `json:"name"`
	Hostname  string `json:"hostname"`
	ExpiresAt int64  `json:"expires_at"`
}

// PendingPairingList is every machine waiting for approval.
type PendingPairingList struct {
	Pending []PendingPairing `json:"pending"`
}

// SessionKeyInput asks for a key for one agent session. Calling it again for
// the same agent session returns a new key for the same session, so a lost
// local key file does not lose the session's threads.
type SessionKeyInput struct {
	Agent          string `json:"agent"`            // claude-code, codex, gemini, hermes, opencode, dsh, other
	AgentSessionID string `json:"agent_session_id"` // the agent's own session id
	Cwd            string `json:"cwd,omitempty"`
	Repo           string `json:"repo,omitempty"`
}

// SessionKeyOutput is a new session key for one agent session.
type SessionKeyOutput struct {
	SessionID  string `json:"session_id"`
	SessionKey string `json:"session_key"`
}

// LoginInput logs the owner in with a password. An app names itself in
// DeviceName ("Pixel 9 (Cadenza app)"); a browser is named by the server.
type LoginInput struct {
	Password   string `json:"password"`
	DeviceName string `json:"device_name,omitempty"`
	// RetryID is random (20 to 64 characters) and new for each sign-in: sent
	// again with it within two minutes, the request signs in the same device.
	RetryID string `json:"retry_id,omitempty"`
}

// LoginOutput carries the web session token, for apps that cannot use the
// cookie (the Android app sends it as a Bearer token). When the password was
// right but the owner also has a passkey, there is no token: SecondFactor
// says to finish with passkey-login-finish instead.
type LoginOutput struct {
	Token        string `json:"token,omitempty"`
	Expires      int64  `json:"expires,omitempty"`
	SecondFactor string `json:"second_factor,omitempty"`
}

// SetupInput makes the owner the first time the server runs. On a server set
// up by email the owner has no password: Password must be empty, and
// EmailToken proves the owner's address.
type SetupInput struct {
	Password string `json:"password,omitempty"`
	// AcceptTerms is the terms version the person accepted
	// (Version.Legal.TermsVersion); required when the server has terms.
	AcceptTerms string `json:"accept_terms,omitempty"`
	// SetupToken is the one-time token the server prints in its log at
	// first start; not needed on a Local server's own computer.
	SetupToken string `json:"setup_token,omitempty"`
	// EmailToken is the token from the setup link setup-email sent, on a
	// server set up by email; it works once, in the browser that asked.
	EmailToken string `json:"email_token,omitempty"`
	// Attempt and EmailCode are the attempt setup-email returned and the
	// code from its email: the other way to prove the owner's address, in
	// the browser that asked. The link and the code each end the other.
	Attempt   string `json:"attempt,omitempty"`
	EmailCode string `json:"email_code,omitempty"`
}

// SetupEmailInput asks for the setup code and link on a server set up by email.
type SetupEmailInput struct {
	Email string `json:"email"`
	// Turnstile is the human check's token, when Version.TurnstileSiteKey is set.
	Turnstile string `json:"turnstile,omitempty"`
}

// Me describes the caller.
type Me struct {
	OwnerID string `json:"owner_id"`
	Role    string `json:"role"` // owner, admin or member
	Email   string `json:"email"`
	// PendingEmail is an address waiting for verification; it does not
	// identify the account until verified.
	PendingEmail string `json:"pending_email,omitempty"`
	Name         string `json:"name"`
	Mode         string `json:"mode"` // the server's mode: local or public
	// NeedsPasskey asks for a passkey: this account signs in without one.
	NeedsPasskey bool `json:"needs_passkey,omitempty"`
	// CSRF is the value a browser signed in with the session cookie sends
	// as X-Cadenza-CSRF with every change. A web app on another origin
	// can't read the API's cookie, so it learns the value here.
	CSRF string `json:"csrf,omitempty"`
	// ServerID is the server's own id. A server set up anew at the same
	// address has another one; a backup restored has the one it had. It is no
	// proof: any server can say any id. Older servers don't say it.
	ServerID string `json:"server_id,omitempty"`
}

// Machine is a paired machine as listed to the owner.
type Machine struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	CreatedAt  int64  `json:"created_at"`
	LastSeenAt int64  `json:"last_seen_at"`
	Sessions   int    `json:"sessions"`
	// EndRefused is true when this sign-in can't rename or remove the computer:
	// a device approved by code can only those it paired.
	EndRefused bool `json:"end_refused,omitempty"`
}

// MachineList is the owner's machines.
type MachineList struct {
	Machines []Machine `json:"machines"`
}

// Session is a live agent session, for the owner's machines page.
type Session struct {
	ID         string `json:"id"`
	MachineID  string `json:"machine_id"`
	Machine    string `json:"machine"`
	Agent      string `json:"agent"`
	Cwd        string `json:"cwd,omitempty"`
	Repo       string `json:"repo,omitempty"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt int64  `json:"last_used_at"`
	// EndRefused is Machine's, for ending a session on that computer.
	EndRefused bool `json:"end_refused,omitempty"`
}

// SessionList is the agent sessions on a machine.
type SessionList struct {
	Sessions []Session `json:"sessions"`
}

// RenameMachineInput gives a machine a new name.
type RenameMachineInput struct {
	Name string `json:"name"`
}
