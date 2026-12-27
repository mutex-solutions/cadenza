package keywire

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
)

// What a message of this version says of itself.
const (
	KindKey = "key"
	Suite   = "xwing-hkdf256-chacha20poly1305"

	OpCheck = "check" // may the helper go on?
	OpEnd   = "end"   // the helper is done
	opPair  = "pair"
)

// Why a helper ended a request.
const (
	EndExit     = "exit"     // the program is done, or gone
	EndDeadline = "deadline" // the time is up
	EndStop     = "stop"     // the owner stopped it
	EndClock    = "clock"    // the computer's clocks don't agree
	EndAdmin    = "admin"    // agents may be able to take the key after all
	EndEcho     = "echo"     // a reply had the key in it
	EndLost     = "lost"     // the sealed key didn't arrive
)

// The words in front of a message when it is signed. They keep a signature of
// one kind of message from standing for another.
const (
	PrefixRequest   = "cadenza key request v1\n"
	PrefixStatement = "cadenza key statement v1\n"
	PrefixPair      = "cadenza key pair v1\n"
)

var strict64 = base64.RawURLEncoding.Strict()

// Base64 is how bytes stand in every message.
func Base64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// FromBase64 reads the one spelling Base64 writes, or is ErrMalformed.
func FromBase64(s string) ([]byte, error) {
	b, err := strict64.DecodeString(s)
	if err != nil || Base64(b) != s { // the decoder skips line breaks
		return nil, ErrMalformed
	}
	return b, nil
}

// HelperID is the name of the helper with this public key.
func HelperID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:8])
}

// Verify checks that pub signed the message after prefix. It is nil or
// ErrSignature.
func Verify(pub ed25519.PublicKey, prefix string, s Signed) error {
	if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, append([]byte(prefix), s.Body...), s.Sig) {
		return ErrSignature
	}
	return nil
}

// Every message is written by hand, for the apps write and check the same
// bytes: this order of keys, no spaces, and only these two letters escaped.
var escaped = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

func text(s string) string { return `"` + escaped.Replace(s) + `"` }

func number(n int64) string { return strconv.FormatInt(n, 10) }

// EncodeRequest writes a request, or is ErrMalformed for one ParseRequest
// would refuse.
func EncodeRequest(r Request) ([]byte, error) {
	if r.V != 1 || r.Kind != KindKey || r.Suite != Suite || !r.fits() {
		return nil, ErrMalformed
	}
	body := writeRequest(r)
	if len(body) > maxBody {
		return nil, ErrMalformed
	}
	return body, nil
}

func writeRequest(r Request) []byte {
	methods, fields := make([]string, len(r.Methods)), make([]string, len(r.Fields))
	for i, m := range r.Methods {
		methods[i] = text(m)
	}
	for i, f := range r.Fields {
		fields[i] = `{"name":` + text(f.Name) + `,"label":` + text(f.Label) + `}`
	}
	return []byte(`{"v":` + strconv.Itoa(r.V) + `,"kind":` + text(r.Kind) + `,"id":` + text(r.ID) + `,"server":` + text(r.Server) +
		`,"account":` + text(r.Account) + `,"machine":` + text(r.Machine) + `,"helper":` + text(r.Helper) + `,"profile":` + text(r.Profile) +
		`,"address":` + text(r.Address) + `,"methods":[` + strings.Join(methods, ",") + `],"fields":[` + strings.Join(fields, ",") +
		`],"asked":` + number(r.Asked) + `,"deadline":` + number(r.Deadline) + `,"admin":` + text(string(r.Admin)) + `,"suite":` + text(r.Suite) +
		`,"key":` + text(Base64(r.Key)) + `,"says_agent":` + text(r.SaysAgent) + `,"says_task":` + text(r.SaysTask) + `,"says_why":` + text(r.SaysWhy) + `}`)
}

// ParseRequest reads a request: ErrUpdate for one of a later version,
// ErrMalformed for anything EncodeRequest doesn't write. Whoever reads it
// still checks its signature, and that it is about the right helper.
func ParseRequest(body []byte) (Request, error) {
	if err := readable(body, map[string]any{"v": float64(1), "kind": KindKey, "suite": Suite}); err != nil {
		return Request{}, err
	}
	var in struct {
		V                                                            int
		Kind, ID, Server, Account, Machine, Helper, Profile, Address string
		Methods                                                      []string
		Fields                                                       []Field
		Asked, Deadline                                              int64
		Admin                                                        Admin
		Suite, Key                                                   string
		SaysAgent                                                    string `json:"says_agent"`
		SaysTask                                                     string `json:"says_task"`
		SaysWhy                                                      string `json:"says_why"`
	}
	if json.Unmarshal(body, &in) != nil {
		return Request{}, ErrMalformed
	}
	key, err := FromBase64(in.Key)
	if err != nil {
		return Request{}, err
	}
	r := Request{V: in.V, Kind: in.Kind, ID: in.ID, Server: in.Server, Account: in.Account, Machine: in.Machine, Helper: in.Helper,
		Profile: in.Profile, Address: in.Address, Methods: in.Methods, Fields: in.Fields, Asked: in.Asked, Deadline: in.Deadline, Admin: in.Admin,
		Suite: in.Suite, Key: key, SaysAgent: in.SaysAgent, SaysTask: in.SaysTask, SaysWhy: in.SaysWhy}
	if len(body) > maxBody || string(writeRequest(r)) != string(body) || !r.fits() {
		return Request{}, ErrMalformed
	}
	return r, nil
}

// EncodeStatement writes what a helper tells the server.
func EncodeStatement(s Statement) []byte {
	return []byte(`{"v":1,"op":` + text(s.Op) + `,"id":` + text(s.ID) + `,"helper":` + text(s.Helper) + `,"at":` + number(s.At) +
		`,"uses":` + strconv.Itoa(s.Uses) + `,"status":` + strconv.Itoa(s.Status) + `,"reason":` + text(s.Reason) + `}`)
}

// ParseStatement reads it, as ParseRequest reads a request.
func ParseStatement(body []byte) (Statement, error) {
	if err := readable(body, map[string]any{"v": float64(1)}); err != nil {
		return Statement{}, err
	}
	var s Statement
	if json.Unmarshal(body, &s) != nil {
		return Statement{}, ErrMalformed
	}
	if s.Op != OpCheck && s.Op != OpEnd {
		return Statement{}, ErrUpdate
	}
	if string(EncodeStatement(s)) != string(body) || !s.fits() {
		return Statement{}, ErrMalformed
	}
	return s, nil
}

// EncodePair writes a helper's statement of who it is.
func EncodePair(p Pair) []byte {
	return []byte(`{"v":1,"op":` + text(opPair) + `,"server":` + text(p.Server) + `,"account":` + text(p.Account) + `,"machine":` + text(p.Machine) +
		`,"user":` + text(p.User) + `,"helper":` + text(p.Helper) + `,"public":` + text(Base64(p.Public)) + `,"os":` + text(p.OS) + `,"at":` + number(p.At) + `}`)
}

// ParsePair reads it, as ParseRequest reads a request. Helper is the name of
// Public; the signature is still to be checked, with Public.
func ParsePair(body []byte) (Pair, error) {
	if err := readable(body, map[string]any{"v": float64(1), "op": opPair}); err != nil {
		return Pair{}, err
	}
	var in struct {
		Context
		User, Helper, Public, OS string
		At                       int64
	}
	if json.Unmarshal(body, &in) != nil {
		return Pair{}, ErrMalformed
	}
	pub, err := FromBase64(in.Public)
	if err != nil {
		return Pair{}, err
	}
	p := Pair{Context: in.Context, User: in.User, Helper: in.Helper, OS: in.OS, Public: pub, At: in.At}
	if string(EncodePair(p)) != string(body) || !p.fits() {
		return Pair{}, ErrMalformed
	}
	return p, nil
}

// readable looks at a message loosely first, so that one of a later version is
// told apart from a broken one. says is what it has to say of itself.
func readable(body []byte, says map[string]any) error {
	var head map[string]any
	if json.Unmarshal(body, &head) != nil || head == nil {
		return ErrMalformed
	}
	for key, want := range says {
		if head[key] != want {
			return ErrUpdate
		}
	}
	return nil
}
