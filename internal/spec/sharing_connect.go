package spec

// Connecting a server to a Public source that holds its copies.

// ConnectionRequestInput is a server asking a Public source to hold its
// copies: the name its owner sees on the confirm page.
type ConnectionRequestInput struct {
	Name string `json:"name"`
}

// ConnectionRequest is the source's answer: the code both sides show, the
// secret the asking server polls with, and the page its owner confirms on.
type ConnectionRequest struct {
	ID         string `json:"id"`
	Code       string `json:"code"`
	Secret     string `json:"secret"`
	Expires    int64  `json:"expires"`
	ConfirmURL string `json:"confirm_url"`
}

// ConnectionPollInput proves the poll comes from the server that asked.
type ConnectionPollInput struct {
	Secret string `json:"secret"`
}

// ConnectionPoll is pending, connected, denied or expired; Token, the key
// for the copies this connection makes, comes once.
type ConnectionPoll struct {
	Status  string `json:"status"`
	Token   string `json:"token,omitempty"`
	Account string `json:"account,omitempty"`
}

// PendingConnection is what the confirm page shows for a code.
type PendingConnection struct {
	Name    string `json:"name"`
	From    string `json:"from"`
	Created int64  `json:"created"`
	Expires int64  `json:"expires"`
}

// ConnectionCodeInput confirms or refuses a connection by its code.
type ConnectionCodeInput struct {
	Code string `json:"code"`
}

// ConnectionApproved names the server that may now publish copies here.
type ConnectionApproved struct {
	Name string `json:"name"`
}

// ConnectionStartInput connects this server to the Public source whose web
// address this is.
type ConnectionStartInput struct {
	URL string `json:"url"`
}

// ConnectionStart is a connection this server started: the code to check on
// the other side, where to confirm, and its status; HostID is the share host
// it became once connected.
type ConnectionStart struct {
	ID         string `json:"id"`
	Code       string `json:"code"`
	ConfirmURL string `json:"confirm_url"`
	Expires    int64  `json:"expires"`
	Status     string `json:"status"`
	HostID     string `json:"host_id,omitempty"`
}
