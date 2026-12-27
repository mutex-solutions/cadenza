// Package keywire holds what the CLI, the key helper and the server say to
// each other when an agent's program needs a key: the messages' types and the
// few rules all three must agree on. It does no I/O.
package keywire

import (
	"crypto/ed25519"
	"errors"
)

// Admin says whether agents on a computer run as an administrator, and so
// could take a key from its helper.
type Admin string

// The three answers, from weakest to strongest warning.
const (
	AdminNo      Admin = "no"
	AdminUnknown Admin = "unknown"
	AdminYes     Admin = "yes"
)

// Request is one request for a key, as the helper signs it.
type Request struct {
	V         int
	Kind      string
	ID        string
	Server    string
	Account   string
	Machine   string
	Helper    string
	Profile   string
	Address   string
	Methods   []string
	Fields    []Field
	Asked     int64
	Deadline  int64
	Admin     Admin
	Suite     string
	Key       []byte
	SaysAgent string
	SaysTask  string
	SaysWhy   string
}

// Field is one value the person is asked for.
type Field struct{ Name, Label string }

// Statement is what a helper tells the server about a running request.
type Statement struct {
	Op     string
	ID     string
	Helper string
	At     int64
	Uses   int
	Status int
	Reason string
}

// Context names where a helper belongs: the server, the account and the
// computer.
type Context struct {
	Server  string `json:"server"`
	Account string `json:"account"`
	Machine string `json:"machine"`
}

// Pair is a helper's statement of who it is, signed with the key it names.
type Pair struct {
	Context
	User   string
	Helper string
	OS     string
	Public ed25519.PublicKey
	At     int64
}

// Signed is a message and its signature. Body is exactly what was signed.
type Signed struct{ Body, Sig []byte }

// ErrUpdate is a message from a newer version than this one; ErrMalformed is
// one no version writes; ErrSignature is one the key it is checked with did
// not sign.
var (
	ErrUpdate    = errors.New("update")
	ErrMalformed = errors.New("malformed")
	ErrSignature = errors.New("signature")
)

// Profile is a service a key can be used with, and how a program is told.
type Profile struct {
	Name    string
	Label   string
	Address string
	Methods []string
	PassEnv []string          // gets the pass that stands in for the key
	SetEnv  map[string]string // set as they are; EnvAdapter stands for the adapter's address
}

// Control is the line a program sends on the helper's socket.
type Control struct {
	Op        string `json:"op"`
	ID        string `json:"id,omitempty"`
	Profile   string `json:"profile,omitempty"`
	Server    string `json:"server,omitempty"`
	Account   string `json:"account,omitempty"`
	Machine   string `json:"machine,omitempty"`
	SaysAgent string `json:"says_agent,omitempty"`
	SaysTask  string `json:"says_task,omitempty"`
	SaysWhy   string `json:"says_why,omitempty"`
}

// Reply is the line the helper answers with.
type Reply struct {
	OK        bool   `json:"ok"`
	Why       string `json:"why,omitempty"`
	ID        string `json:"id,omitempty"`
	Request   string `json:"request,omitempty"`
	Sig       string `json:"sig,omitempty"`
	Statement string `json:"statement,omitempty"`
	Pass      string `json:"pass,omitempty"`
	Issuer    string `json:"issuer,omitempty"`
	Helper    string `json:"helper,omitempty"`
	Paired    bool   `json:"paired,omitempty"`
	Admin     Admin  `json:"admin,omitempty"`
	Deadline  int64  `json:"deadline,omitempty"`
	Uses      int    `json:"uses"`
	Last      int    `json:"last"`
}

// Post is what the CLI and the helper send to the server.
type Post struct {
	Request   string `json:"request,omitempty"`
	Statement string `json:"statement,omitempty"`
	Sig       string `json:"sig"`
}

// State is where a request or a helper stands, as the server answers.
type State struct {
	State  string `json:"state"`
	Result string `json:"result"`
	Sealed string `json:"sealed,omitempty"`
	Warned Admin  `json:"warned,omitempty"`
}
