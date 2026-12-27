package spec

import "github.com/mutex-solutions/cadenza/internal/pkg/keywire"

// FeatureAgentKeys names that a person can let an agent's program use a key without
// giving the agent the key. A server names it only while that is switched on,
// so ServerFeatures leaves it out.
const FeatureAgentKeys = "agent-keys"

// AuthKeyHelper is the helper of the request the call names, by its signed
// statement.
const AuthKeyHelper Auth = "key-helper"

const (
	// GuardKeyMachine takes a session key, for its own computer only.
	GuardKeyMachine Guard = "key-machine"
	// GuardKeyHelper takes the helper that signed the request, for that request only.
	GuardKeyHelper Guard = "key-helper"
)

// KeyHelperRow is one computer whose helper can use keys.
type KeyHelperRow struct {
	Machine string `json:"machine"`
	Name    string `json:"name"`
	State   string `json:"state"`
	// Round starts at 1 and goes up each time the computer is blocked or removed.
	Round     int           `json:"round"`
	Warned    keywire.Admin `json:"warned"`
	Statement string        `json:"statement"`
	Sig       string        `json:"sig"`
}

// KeyHelperList is the owner's computers with a helper.
type KeyHelperList struct {
	Helpers []KeyHelperRow `json:"helpers"`
}

// KeyRequestRow is one request for a key, open or closed.
type KeyRequestRow struct {
	ID      string        `json:"id"`
	Machine string        `json:"machine"`
	Warned  keywire.Admin `json:"warned"`
	Request string        `json:"request"`
	Sig     string        `json:"sig"`
	State   string        `json:"state"`
	Result  string        `json:"result"`
	Uses    int           `json:"uses"`
	Status  int           `json:"status"`
	// Mine: this sign-in's answer was the first.
	Mine bool `json:"mine"`
	// LastReportMissing: it closed without the helper's last count.
	LastReportMissing bool `json:"last_report_missing"`
}

// KeyRequestList is the owner's requests for a key.
type KeyRequestList struct {
	Requests []KeyRequestRow `json:"requests"`
}

// Approve lets a computer's helper ask for keys.
type Approve struct {
	Helper string `json:"helper"`
	// Round is that of the row the person acted on.
	Round int           `json:"round"`
	Warn  keywire.Admin `json:"warn"`
	// Unblock is set only to allow a blocked computer again.
	Unblock bool `json:"unblock,omitempty"`
}

// KeyHelperBlock stops a computer's helper from asking.
type KeyHelperBlock struct {
	Helper string `json:"helper"`
}

// Answer is a key, sealed for the helper that asked.
type Answer struct {
	Sealed string `json:"sealed"`
	// SeenWarn is the strongest warning shown when the person sent it.
	SeenWarn keywire.Admin `json:"seen_warn"`
}

// KeyState is where a request or a helper stands after its owner changed it.
type KeyState struct {
	State string `json:"state"`
}

// KeyStateWarned also gives the strongest warning the server has seen for the
// computer.
type KeyStateWarned struct {
	State  string        `json:"state"`
	Warned keywire.Admin `json:"warned"`
}

// KeyEndpoints are the calls about keys for agents. They stand apart from
// Endpoints: a server answers them only while the feature is switched on, and
// the reference, the guide, MCP and help never list them.
var KeyEndpoints = []Endpoint{
	{Name: "key-context", Method: "GET", Path: "/api/v1/key-context", Auth: AuthSession, Guard: GuardKeyMachine,
		Summary: "The server, account and computer a helper is paired with.", Output: keywire.Context{}},
	{Name: "key-helper-pair", Method: "POST", Path: "/api/v1/key-helpers", Auth: AuthSession, Guard: GuardKeyMachine,
		Summary: "Name this computer's helper.", Input: keywire.Post{}, Output: KeyStateWarned{}},
	{Name: "key-helpers", Method: "GET", Path: "/api/v1/key-helpers", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "The computers with a helper.", Output: KeyHelperList{}},
	{Name: "key-helper-approve", Method: "POST", Path: "/api/v1/key-helpers/{machine}/approve", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Allow requests from a computer.", Input: Approve{}, Output: KeyStateWarned{}},
	{Name: "key-helper-block", Method: "POST", Path: "/api/v1/key-helpers/{machine}/block", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Block requests from a computer.", Input: KeyHelperBlock{}, Output: KeyState{}},
	{Name: "key-helper-remove", Method: "DELETE", Path: "/api/v1/key-helpers/{machine}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Remove a computer's helper.", Output: KeyState{}},
	{Name: "key-ask", Method: "POST", Path: "/api/v1/key-requests", Auth: AuthSession, Guard: GuardKeyMachine,
		Summary: "Ask for a key.", Input: keywire.Post{}, Output: KeyStateWarned{}},
	{Name: "key-requests", Method: "GET", Path: "/api/v1/key-requests", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "The requests for a key.", Output: KeyRequestList{}},
	{Name: "key-request", Method: "GET", Path: "/api/v1/key-requests/{id}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "One request for a key.", Output: KeyRequestRow{}},
	{Name: "key-answer", Method: "POST", Path: "/api/v1/key-requests/{id}/answer", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Send the key.", Input: Answer{}, Output: KeyState{}},
	{Name: "key-refuse", Method: "POST", Path: "/api/v1/key-requests/{id}/refuse", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Refuse a request.", Output: KeyState{}},
	{Name: "key-stop", Method: "POST", Path: "/api/v1/key-requests/{id}/stop", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Stop the use of a key.", Output: KeyState{}},
	{Name: "key-check", Method: "POST", Path: "/api/v1/key-requests/{id}/check", Auth: AuthKeyHelper, Guard: GuardKeyHelper,
		Summary: "Whether the helper may go on.", Input: keywire.Post{}, Output: keywire.State{}},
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
