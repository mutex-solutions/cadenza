// Package keywire holds what the CLI, the browser and the server say to
// each other when an agent's program needs a key: the messages' types and the
// few rules all three must agree on. It does no I/O.
package keywire

import (
	"crypto/ed25519"
	"errors"
	"fmt"
)

// Duration limits a request or grant in seconds; zero means only the automatic launch.
type Duration int64

// Durations, delivery methods, operations and launch results.
const (
	Once        Duration = 0
	QuarterHour Duration = 900
	Hour        Duration = 3600
	Day         Duration = 86400
	Env                  = "env"
	Stdin                = "stdin"
	Fill                 = "fill"
	Username             = "username"
	Password             = "password"
	OTP                  = "otp"
	Token                = "token"
	Other                = "other"
	Passkey              = "passkey" // nothing is given: the person signs in themselves
	Automatic            = "auto"
	Run                  = "run"
	OpStart              = "start"
	OpReport             = "report"
	Running              = "running"
	Worked               = "worked"
	Failed               = "failed"
	DidNotRun            = "did_not_run"
	Unknown              = "unknown"
)

// Valid reports whether this scope can be requested or granted.
func (d Duration) Valid() bool { return d == Once || d == QuarterHour || d == Hour || d == Day }

// Field identifies a variable, input line or browser place. It never holds an answer.
type Field struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

// Request binds the session and the first launch. All times are Unix seconds.
type Request struct {
	V                                                          int
	Kind, ID, Server, Account, Machine, Helper, Agent, Session string
	Asked, Deadline                                            int64
	Name, Method, Site                                         string
	Fields                                                     []Field
	Submit                                                     string
	Duration                                                   Duration
	Why                                                        string
	Argv                                                       []string
	Program, Folder                                            string
	Vars                                                       []string // NAME=value: what the agent added for the program
	System                                                     bool     // only the system's owner can change the program or a folder above it
	Swap                                                       bool     // the computer's swap may be readable
	Unlocked                                                   bool     // the helper's memory for the values isn't locked
	Keeps                                                      bool     // the browser's profile stays, with what is filled in
	Input                                                      bool     // the agent can send the program input, and with it more to do
	Suite                                                      string
	Key                                                        []byte `json:"-"`
}

// Statement is signed for exactly one operation. Only program starts
// carry commands. Page is an origin, only for a wrong-site report. Submitted
// says that the button was pressed, only after a page was filled.
type Statement struct {
	Op, ID, Helper          string
	At                      int64
	Attempt                 int64
	Kind, Method            string
	Argv                    []string
	Program, Folder, Result string
	Status                  int
	Reason, Page            string
	Submitted               bool
	Uses                    int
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

// ErrUpdate is a message of another version than this one; ErrMalformed is
// one no version writes, and ErrTooLong such a one of which only the length is
// wrong; ErrSignature is one the key it is checked with did not sign.
var (
	ErrUpdate    = errors.New("update")
	ErrMalformed = errors.New("malformed")
	ErrSignature = errors.New("signature")
	ErrTooLong   = fmt.Errorf("%w: too long", ErrMalformed)
)

// Post is what the CLI and the helper send to the server.
type Post struct {
	Request   string `json:"request,omitempty"`
	Statement string `json:"statement,omitempty"`
	Sig       string `json:"sig"`
}

// State is where a request or a helper stands, as the server answers.
type State struct {
	State      string   `json:"state"`
	Authorized bool     `json:"authorized,omitempty"` // only a matching start can say yes
	Result     string   `json:"result"`
	Sealed     string   `json:"sealed,omitempty"`
	Duration   Duration `json:"duration,omitempty"`
	Remaining  int64    `json:"remaining,omitempty"`
	Attempt    int64    `json:"attempt,omitempty"`
	ID         string   `json:"id,omitempty"`
	Until      int64    `json:"until,omitempty"`
}

// Status is machine-scoped. Only a session can see names and grant IDs.
type Status struct {
	State    string `json:"state"`
	HelperID string `json:"helper_id"`
	Round    int    `json:"round"`
}

// Grants contains the grants of one authenticated session.
type Grants struct {
	Grants []Grant `json:"grants"`
}

// Grant gives enough context to reconcile a missing local keeper.
type Grant struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Method string `json:"method"`
	Site   string `json:"site"`
	Until  int64  `json:"until"`
	State  string `json:"state"`
	Result string `json:"result"`
}

// Computer, request and closure words. The receipt counts starts separately
// from the grant: a command may still run after the grant ends.
const (
	Unpaired = "unpaired"
	New      = "new"
	Allowed  = "allowed"
	Blocked  = "blocked"
	NoMatch  = "nomatch"
	Removed  = "removed"
	Waiting  = "waiting"
	Sent     = "sent"
	Live     = "live"
	Closed   = "closed"
	Refused  = "refused"
	Expired  = "expired"
	Stopped  = "stopped"
	Ended    = "ended"
	Over     = "over"
	Consumed = "consumed"
	Lost     = "lost"
	Unheard  = "unheard" // a run ended because its computer couldn't ask the server whether the key was stopped
	Offline  = "offline"
	Busy     = "busy"
	Restored = "restored"
	Off      = "off"
	Upgraded = "upgraded"
	Done     = "done" // the person signed in themselves
)
