package spec

import "github.com/mutex-solutions/cadenza/internal/pkg/keywire"

// FeatureAgentKeys names that a person can let an agent fill a page or run a program without
// giving the agent the key. A server names it only while that is switched on,
// so ServerFeatures leaves it out.
//
// The number is keywire.Version. Whoever changes what is said about keys gives both the
// next one: an app, a command and a server of two shapes can't read each other.
const FeatureAgentKeys = "agent-keys-v3"

// AuthKeyHelper is the helper of the request the call names, by its signed
// statement.
const AuthKeyHelper Auth = "key-helper"

const (
	// GuardKeyMachine takes a session key, for its own computer only.
	GuardKeyMachine Guard = "key-machine"
	// GuardKeyHelper takes the helper that signed the request, for that request only.
	GuardKeyHelper Guard = "key-helper"
)

// KeyHelperRow describes the current identity, even after removal.
type KeyHelperRow struct {
	Machine   string `json:"machine"`
	Name      string `json:"name"`
	HelperID  string `json:"helper_id"`
	State     string `json:"state"`
	Round     int    `json:"round"`
	Statement string `json:"statement"`
	Sig       string `json:"sig"`
}

// KeyHelperList lists the account’s computers.
type KeyHelperList struct {
	Helpers []KeyHelperRow `json:"helpers"`
}

// KeyRun is one of the first hundred authorizations. Launched is independent
// of result: a confirmed launch can subsequently lose its heartbeat.
// For fills, worked means filled, failed means partial and did_not_run means
// no write. Argv, program and folder are empty in the list of requests, and
// cut says that a long command has only its start here.
// Reason is a word of a fixed list, and page always empty.
type KeyRun struct {
	Attempt  int64    `json:"attempt"`
	Kind     string   `json:"kind"`
	At       int64    `json:"at"`
	Reported int64    `json:"reported"`
	Launched bool     `json:"launched"`
	Result   string   `json:"result"`
	Code     int      `json:"code"`
	Argv     []string `json:"argv"`
	Program  string   `json:"program"`
	Folder   string   `json:"folder"`
	Cut      bool     `json:"cut"`
	Reason   string   `json:"reason"`
	Page     string   `json:"page"`
	// Submitted: the page was filled, and the browser was seen to send its form to the site.
	Submitted bool `json:"submitted"`
}

// KeyRequestRow is the same in detail and history but for the commands. HelperID is current;
// removed also covers a replaced identity, and gone says that the computer has
// none any more. User is whom the current one is for, for a device that
// compared its words with another user in them. Counts include unlisted attempts.
// Request is the exact signed keywire.Request. Read site, fields and submit
// from those bytes only, after checking the signature and pin.
type KeyRequestRow struct {
	ID        string   `json:"id"`
	Machine   string   `json:"machine"`
	Name      string   `json:"name"`
	HelperID  string   `json:"helper_id"`
	User      string   `json:"user,omitempty"`
	Gone      bool     `json:"gone,omitempty"`
	Removed   bool     `json:"removed"`
	Request   string   `json:"request"`
	Sig       string   `json:"sig"`
	State     string   `json:"state"`
	Result    string   `json:"result"`
	Mine      bool     `json:"mine"`
	Asked     int64    `json:"asked"`
	Given     int64    `json:"given"`
	Duration  int64    `json:"duration"`
	Until     int64    `json:"until"`
	Closed    int64    `json:"closed"`
	Confirmed int64    `json:"confirmed"`
	Unknown   int64    `json:"unknown"`
	DidNotRun int64    `json:"did_not_run"`
	Runs      []KeyRun `json:"runs"`
}

// KeyRequestList contains the same rows as the detail call, without the
// commands of their runs.
type KeyRequestList struct {
	Requests []KeyRequestRow `json:"requests"`
}

// Approve allows the identity and round that were compared.
type Approve struct {
	Helper  string `json:"helper"`
	Round   int    `json:"round"`
	Unblock bool   `json:"unblock,omitempty"`
}

// KeyHelperBlock identifies the exact pairing being blocked.
type KeyHelperBlock struct {
	Helper string `json:"helper"`
	Round  int    `json:"round"`
}

// Answer binds a public duration to a sealed answer.
type Answer struct {
	Sealed   string `json:"sealed"`
	Duration int64  `json:"duration"`
}

// KeyState names the resulting state and, on contention, the existing request.
type KeyState struct {
	State string `json:"state"`
	ID    string `json:"id,omitempty"`
}

// KeyEndpoints are the calls about keys for agents. They stand apart from
// Endpoints: a server answers them only while the feature is switched on, and
// the reference, the guide, MCP and help never list them.
var KeyEndpoints = []Endpoint{
	{Name: "key-context", Method: "GET", Path: "/api/v1/key-context", Auth: AuthMachine, Guard: GuardMachineKey,
		Summary: "The server, account and computer a helper is paired with.", Output: keywire.Context{}},
	{Name: "key-helper-pair", Method: "POST", Path: "/api/v1/key-helpers", Auth: AuthMachine, Guard: GuardMachineKey,
		Summary: "Name this computer's helper.", Input: keywire.Post{}, Output: KeyState{}},
	{Name: "key-status", Method: "GET", Path: "/api/v1/key-status", Auth: AuthMachine, Guard: GuardMachineKey, Summary: "This computer's pairing.", Output: keywire.Status{}},
	{Name: "key-grants", Method: "GET", Path: "/api/v1/key-grants", Auth: AuthSession, Guard: GuardKeyMachine, Summary: "This session's requests.", Output: keywire.Grants{}},
	{Name: "key-helpers", Method: "GET", Path: "/api/v1/key-helpers", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "The computers with a helper.", Output: KeyHelperList{}},
	{Name: "key-helper-approve", Method: "POST", Path: "/api/v1/key-helpers/{machine}/approve", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Allow requests from a computer.", Input: Approve{}, Output: KeyState{}},
	{Name: "key-helper-block", Method: "POST", Path: "/api/v1/key-helpers/{machine}/block", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Block requests from a computer.", Input: KeyHelperBlock{}, Output: KeyState{}},
	{Name: "key-helper-nomatch", Method: "POST", Path: "/api/v1/key-helpers/{machine}/nomatch", Auth: AuthOwner, Guard: GuardOwnerOnly, Summary: "The words differ.", Input: KeyHelperBlock{}, Output: KeyState{}},
	{Name: "key-helper-remove", Method: "DELETE", Path: "/api/v1/key-helpers/{machine}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Remove a computer's helper.", Output: KeyState{}},
	{Name: "key-ask", Method: "POST", Path: "/api/v1/key-requests", Auth: AuthSession, Guard: GuardKeyMachine,
		Summary: "Ask for a key.", Input: keywire.Post{}, Output: KeyState{}},
	{Name: "key-requests", Method: "GET", Path: "/api/v1/key-requests", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "The requests for a key.", Output: KeyRequestList{}},
	{Name: "key-request", Method: "GET", Path: "/api/v1/key-requests/{id}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "One request for a key.", Output: KeyRequestRow{}},
	{Name: "key-answer", Method: "POST", Path: "/api/v1/key-requests/{id}/answer", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Send the key.", Input: Answer{}, Output: KeyState{}},
	{Name: "key-done", Method: "POST", Path: "/api/v1/key-requests/{id}/done", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Say that you signed in yourself.", Output: KeyState{}},
	{Name: "key-refuse", Method: "POST", Path: "/api/v1/key-requests/{id}/refuse", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Refuse a request.", Output: KeyState{}},
	{Name: "key-stop", Method: "POST", Path: "/api/v1/key-requests/{id}/stop", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Stop the use of a key.", Output: KeyState{}},
	{Name: "key-check", Method: "POST", Path: "/api/v1/key-requests/{id}/check", Auth: AuthKeyHelper, Guard: GuardKeyHelper,
		Summary: "Whether the helper may go on.", Input: keywire.Post{}, Output: keywire.State{}},
	{Name: "key-start", Method: "POST", Path: "/api/v1/key-requests/{id}/start", Auth: AuthKeyHelper, Guard: GuardKeyHelper, Summary: "Authorize a single launch.", Input: keywire.Post{}, Output: keywire.State{}},
	{Name: "key-report", Method: "POST", Path: "/api/v1/key-requests/{id}/report", Auth: AuthKeyHelper, Guard: GuardKeyHelper, Summary: "Report a launch or its result.", Input: keywire.Post{}, Output: keywire.State{}},
	{Name: "key-end", Method: "POST", Path: "/api/v1/key-requests/{id}/end", Auth: AuthKeyHelper, Guard: GuardKeyHelper,
		Summary: "The helper is done.", Input: keywire.Post{}, Output: keywire.State{}},
}

// LookupKey finds a call about keys by name. Ask only where the feature is on.
func LookupKey(name string) (Endpoint, bool) {
	for _, e := range KeyEndpoints {
		if e.Name == name {
			return e, true
		}
	}
	return Endpoint{}, false
}
