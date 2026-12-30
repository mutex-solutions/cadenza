package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// maxKeyBody is room for a sealed answer or a signed request, and little more.
const maxKeyBody = 64 << 10

// keyOps are the calls a computer signs, and what it signs them as.
var keyOps = map[string]string{"key-check": keywire.OpCheck, "key-start": keywire.OpStart, "key-report": keywire.OpReport, "key-end": keywire.OpEnd}

// NewKeyCalls answer the calls about keys with s.
func NewKeyCalls(s *keyuse.Service) KeyCalls {
	k := keyCalls{s}
	handlers := map[string]handler{}
	for _, part := range []map[string]handler{k.computer(), k.agent(), k.owner(), k.signed()} {
		for name, h := range part {
			handlers[name] = h
		}
	}
	return KeyCalls{Guard: k.guard, Handle: func(w http.ResponseWriter, r *http.Request, e spec.Endpoint, p *accessdomain.Principal) error {
		h, ok := handlers[e.Name]
		if !ok {
			return noKeysYet()
		}
		return h(w, r, p)
	}}
}

type (
	keyCalls    struct{ s *keyuse.Service }
	pairingCall func(context.Context, keyuse.Computer, keyuse.Pairing) (keyuse.KeyState, error)
	signedCall  func(ctx context.Context, id, statement, sig string) (keywire.State, error)
)

// guard lets in only what the computer of the request in the path signed, for
// this call. It leaves the body as it was, for the handler.
func (k keyCalls) guard(r *http.Request, e spec.Endpoint) (*accessdomain.Principal, error) {
	raw, err := readKeyBody(r)
	if err != nil {
		return nil, err
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var in keywire.Post
	if err := parseKey(raw, &in); err != nil {
		return nil, err
	}
	return nil, k.s.CheckSigned(r.Context(), keyOps[e.Name], r.PathValue("id"), in.Statement, in.Sig)
}

// computer has the calls a computer makes with its own key.
func (k keyCalls) computer() map[string]handler {
	return map[string]handler{
		"key-context": func(w http.ResponseWriter, _ *http.Request, p *accessdomain.Principal) error {
			return ok(w, k.s.Context(computerOf(p)))
		},
		"key-status": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(k.s.Status(r.Context(), computerOf(p)))
		},
		"key-helper-pair": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in keywire.Post
			if err := decodeKey(r, &in); err != nil {
				return err
			}
			return keyState(w)(k.s.PairHelper(r.Context(), computerOf(p), in.Statement, in.Sig))
		},
	}
}

// agent has the calls of an agent's session.
func (k keyCalls) agent() map[string]handler {
	return map[string]handler{
		"key-ask": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in keywire.Post
			if err := decodeKey(r, &in); err != nil {
				return err
			}
			return keyState(w)(k.s.Ask(r.Context(), agentOf(p), in.Request, in.Sig))
		},
		"key-grants": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.KeyGrantsToSpec)(k.s.Grants(r.Context(), agentOf(p))))
		},
	}
}

// owner has the calls of the person who owns the account.
func (k keyCalls) owner() map[string]handler {
	return map[string]handler{
		"key-helpers": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.KeyHelperListToSpec)(k.s.Helpers(r.Context(), p.Owner)))
		},
		"key-helper-approve": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.Approve
			if err := decodeKey(r, &in); err != nil {
				return err
			}
			return keyState(w)(k.s.Approve(r.Context(), personOf(p), r.PathValue("machine"), specmap.KeyApprovalFromSpec(in)))
		},
		"key-helper-block":   k.pairing(k.s.Block),
		"key-helper-nomatch": k.pairing(k.s.NoMatch),
		"key-helper-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return keyState(w)(k.s.RemoveHelper(r.Context(), theirs(p, r)))
		},
		"key-requests": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.KeyRequestListToSpec)(k.s.Requests(r.Context(), personOf(p))))
		},
		"key-request": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.KeyRequestToSpec)(k.s.Request(r.Context(), personOf(p), r.PathValue("id"))))
		},
		"key-answer": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.Answer
			if err := decodeKey(r, &in); err != nil {
				return err
			}
			return keyState(w)(k.s.Answer(r.Context(), personOf(p), r.PathValue("id"), specmap.KeyAnswerFromSpec(in)))
		},
		"key-done": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return keyState(w)(k.s.Done(r.Context(), p.Owner, r.PathValue("id")))
		},
		"key-refuse": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return keyState(w)(k.s.Refuse(r.Context(), p.Owner, r.PathValue("id")))
		},
		"key-stop": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return keyState(w)(k.s.Stop(r.Context(), p.Owner, r.PathValue("id")))
		},
	}
}

// pairing answers a call about the pairing the owner looked at.
func (k keyCalls) pairing(do pairingCall) handler {
	return func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
		var in spec.KeyHelperBlock
		if err := decodeKey(r, &in); err != nil {
			return err
		}
		return keyState(w)(do(r.Context(), theirs(p, r), specmap.KeyPairingFromSpec(in)))
	}
}

// signed has the calls a computer signs for one request.
func (k keyCalls) signed() map[string]handler {
	out := map[string]handler{}
	for name, do := range map[string]signedCall{"key-check": k.s.Check, "key-start": k.s.Start, "key-report": k.s.Report, "key-end": k.s.End} {
		out[name] = func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in keywire.Post
			if err := decodeKey(r, &in); err != nil {
				return err
			}
			return respond(w)(do(r.Context(), r.PathValue("id"), in.Statement, in.Sig))
		}
	}
	return out
}

func keyState(w http.ResponseWriter) func(keyuse.KeyState, error) error {
	return func(v keyuse.KeyState, err error) error { return respond(w)(specmap.KeyStateToSpec(v), err) }
}

func computerOf(p *accessdomain.Principal) keyuse.Computer {
	return keyuse.Computer{Owner: p.Owner, MachineID: p.MachineID}
}

// theirs is the computer in the path, of the person's own account.
func theirs(p *accessdomain.Principal, r *http.Request) keyuse.Computer {
	return keyuse.Computer{Owner: p.Owner, MachineID: r.PathValue("machine")}
}

func agentOf(p *accessdomain.Principal) keyuse.Agent {
	return keyuse.Agent{Computer: computerOf(p), SessionID: p.SessionID, External: p.ExternalID, Name: p.Agent}
}

func personOf(p *accessdomain.Principal) keyuse.Person {
	return keyuse.Person{Owner: p.Owner, SignIn: p.SignIn()}
}

// decodeKey is decode for these calls. A caller that gets the format wrong may
// have put a key into it: no error repeats any of the body, and a field nobody
// knows is refused, not passed over.
func decodeKey(r *http.Request, v any) error {
	raw, err := readKeyBody(r)
	if err != nil {
		return err
	}
	return parseKey(raw, v)
}

func readKeyBody(r *http.Request) ([]byte, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, maxKeyBody))
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		return nil, kernel.Invalid("the request body is larger than 64 KB")
	}
	if err != nil {
		return nil, kernel.Invalid("the request body could not be read")
	}
	return raw, nil
}

func parseKey(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || kernel.JSONHasNUL(raw) {
		return kernel.Invalid("the request body is not what this call takes")
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return kernel.Invalid("the request body is not what this call takes")
	}
	return nil
}
