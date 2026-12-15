package account

// Me describes the caller.
type Me struct {
	OwnerID string `json:"owner_id"`
	Role    string `json:"role"` // owner, admin or member
	Email   string `json:"email"`
	Name    string `json:"name"`
	Mode    string `json:"mode"` // the server's mode: local or public
	// NeedsPasskey asks for a passkey: this account signs in without one (R48).
	NeedsPasskey bool `json:"needs_passkey,omitempty"`
}
