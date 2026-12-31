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

// Version is the number that stands in the name of the feature, in every message
// and in front of what is signed. Nothing of another one is read.
const Version = 3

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
	EndDeadline = "deadline" // the time is up
	EndLost     = "lost"     // the sealed key didn't arrive, or its keeper is gone
	EndCancel   = "cancel"   // the agent took the request back
	EndLogout   = "logout"   // the computer signed out
)

// The words in front of a message when it is signed. They keep a signature of
// one kind of message from standing for another.
const (
	PrefixRequest   = "cadenza key request v3\n"
	PrefixStatement = "cadenza key statement v3\n"
	PrefixPair      = "cadenza key pair v3\n"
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
// bytes: this order of keys, no spaces, with tabs and line feeds escaped.
var escaped = strings.NewReplacer("\t", `\t`, "\n", `\n`, `\`, `\\`, `"`, `\"`)

func text(s string) string { return `"` + escaped.Replace(s) + `"` }

func number(n int64) string { return strconv.FormatInt(n, 10) }

// EncodeRequest writes a request, or is ErrMalformed for one ParseRequest
// would refuse.
func EncodeRequest(r Request) ([]byte, error) {
	if r.V != Version || r.Kind != KindKey || r.Suite != Suite || !r.fits() {
		return nil, ErrMalformed
	}
	body := writeRequest(r)
	if len(body) > MaxRequest {
		return nil, ErrTooLong
	}
	return body, nil
}

func arguments(argv []string) string {
	a := make([]string, len(argv))
	for i, arg := range argv {
		a[i] = text(arg)
	}
	return "[" + strings.Join(a, ",") + "]"
}

func fields(plan []Field) string {
	items := make([]string, len(plan))
	for i, f := range plan {
		items[i] = `{"name":` + text(f.Name) + `,"kind":` + text(f.Kind) + `,"label":` + text(f.Label) + `}`
	}
	return "[" + strings.Join(items, ",") + "]"
}

func writeRequest(r Request) []byte {
	return []byte(`{"v":3,"kind":"key","id":` + text(r.ID) + `,"server":` + text(r.Server) + `,"account":` + text(r.Account) +
		`,"machine":` + text(r.Machine) + `,"helper":` + text(r.Helper) + `,"agent":` + text(r.Agent) + `,"session":` + text(r.Session) +
		`,"asked":` + number(r.Asked) + `,"deadline":` + number(r.Deadline) + `,"name":` + text(r.Name) + `,"method":` + text(r.Method) +
		`,"site":` + text(r.Site) + `,"fields":` + fields(r.Fields) + `,"submit":` + text(r.Submit) +
		`,"duration":` + number(int64(r.Duration)) + `,"why":` + text(r.Why) + `,"argv":` + arguments(r.Argv) + `,"program":` + text(r.Program) +
		`,"folder":` + text(r.Folder) + `,"vars":` + arguments(r.Vars) + `,"system":` + strconv.FormatBool(r.System) +
		`,"swap":` + strconv.FormatBool(r.Swap) + `,"unlocked":` + strconv.FormatBool(r.Unlocked) + `,"keeps":` + strconv.FormatBool(r.Keeps) + `,"input":` + strconv.FormatBool(r.Input) + `,"suite":` + text(r.Suite) + `,"key":` + text(Base64(r.Key)) + `}`)
}

// ParseRequest reads a request: ErrUpdate for one of another version,
// ErrMalformed for anything EncodeRequest doesn't write. Whoever reads it
// still checks its signature, and that it is about the right helper.
func ParseRequest(body []byte) (Request, error) {
	if err := readable(body, map[string]any{"v": float64(Version), "kind": KindKey, "suite": Suite}); err != nil {
		return Request{}, err
	}
	var in struct {
		Request
		Key string
	}
	if json.Unmarshal(body, &in) != nil {
		return Request{}, ErrMalformed
	}
	r := in.Request
	key, err := FromBase64(in.Key)
	if err != nil {
		return Request{}, err
	}
	r.Key = key
	if len(body) > MaxRequest || string(writeRequest(r)) != string(body) || !r.fits() {
		return Request{}, ErrMalformed
	}
	return r, nil
}

// EncodeStatement writes what a helper tells the server.
func EncodeStatement(s Statement) []byte {
	return []byte(`{"v":3,"op":` + text(s.Op) + `,"id":` + text(s.ID) + `,"helper":` + text(s.Helper) + `,"at":` + number(s.At) +
		`,"attempt":` + number(s.Attempt) + `,"kind":` + text(s.Kind) + `,"method":` + text(s.Method) + `,"argv":` + arguments(s.Argv) +
		`,"program":` + text(s.Program) + `,"folder":` + text(s.Folder) + `,"result":` + text(s.Result) + `,"uses":` + strconv.Itoa(s.Uses) + `,"status":` + strconv.Itoa(s.Status) + `,"reason":` + text(s.Reason) + `,"page":` + text(s.Page) + `,"submitted":` + strconv.FormatBool(s.Submitted) + `}`)
}

// ParseStatement reads it, as ParseRequest reads a request.
func ParseStatement(body []byte) (Statement, error) {
	if err := readable(body, map[string]any{"v": float64(Version)}); err != nil {
		return Statement{}, err
	}
	var s Statement
	if json.Unmarshal(body, &s) != nil {
		return Statement{}, ErrMalformed
	}
	if s.Op != OpCheck && s.Op != OpEnd && s.Op != OpStart && s.Op != OpReport {
		return Statement{}, ErrUpdate
	}
	if string(EncodeStatement(s)) != string(body) || !s.fits() {
		return Statement{}, ErrMalformed
	}
	return s, nil
}

// EncodePair writes a helper's statement of who it is.
func EncodePair(p Pair) []byte {
	return []byte(`{"v":3,"op":` + text(opPair) + `,"server":` + text(p.Server) + `,"account":` + text(p.Account) + `,"machine":` + text(p.Machine) +
		`,"user":` + text(p.User) + `,"helper":` + text(p.Helper) + `,"public":` + text(Base64(p.Public)) + `,"os":` + text(p.OS) + `,"at":` + number(p.At) + `}`)
}

// ParsePair reads it, as ParseRequest reads a request. Helper is the name of
// Public; the signature is still to be checked, with Public.
func ParsePair(body []byte) (Pair, error) {
	if err := readable(body, map[string]any{"v": float64(Version), "op": opPair}); err != nil {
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

// readable looks at a message loosely first, so that one of another version is
// told apart from a broken one. says is what it has to say of itself.
func readable(body []byte, says map[string]any) error {
	if len(body) > MaxRequest {
		return ErrMalformed
	}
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
