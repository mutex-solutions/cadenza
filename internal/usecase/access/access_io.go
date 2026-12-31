package access

// PairStartOutput is the answer to starting a pairing: the code to show the owner.
type PairStartOutput struct {
	PairID  string `json:"pair_id"`
	Code    string `json:"code"`   // shown to the user, typed into the app, e.g. "KQ7-4XM"
	Secret  string `json:"secret"` // proves this caller started the pairing; never shown
	Expires int64  `json:"expires"`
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

// PairApproveOutput is the machine the owner just approved.
type PairApproveOutput struct {
	MachineID string `json:"machine_id"`
	Name      string `json:"name"`
}

// PairOrigin is where a pairing request came from. Private is true for a
// private or loopback address with no public forwarding hop; Addr is the
// peer address (or the client a trusted proxy names), tells machines on that
// network apart and is kept only in memory.
type PairOrigin struct {
	Private bool
	Addr    string
}

// PendingPairing is a machine waiting for the owner to approve its pairing.
type PendingPairing struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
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
