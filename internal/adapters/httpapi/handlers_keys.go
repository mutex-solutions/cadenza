package httpapi

import (
	"bytes"
	"context"
	"io"
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// maxKeyBody is more than any call about keys has: a request of 4 KB as text
// in JSON, or a sealed key.
const maxKeyBody = 32 << 10

type keyHandler func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error

// NewKeyCalls answers the calls about keys with the service.
func NewKeyCalls(s *keyuse.Service) KeyCalls {
	k := keyCalls{s}
	handlers := map[string]keyHandler{
		"key-context":        k.context,
		"key-helper-pair":    k.pair,
		"key-helpers":        k.helpers,
		"key-helper-approve": k.approve,
		"key-helper-block":   k.block,
		"key-helper-remove":  k.remove,
		"key-ask":            k.ask,
		"key-requests":       k.requests,
		"key-request":        k.request,
		"key-answer":         k.answer,
		"key-refuse":         k.refuse,
		"key-stop":           k.stop,
		"key-check":          k.check,
		"key-end":            k.end,
	}
	return KeyCalls{Guard: k.guard, Handle: func(w http.ResponseWriter, r *http.Request, e spec.Endpoint, p *accessdomain.Principal) error {
		h, ok := handlers[e.Name]
		if !ok || !mayCall(e.Auth, p) {
			return kernel.Forbidden("this credential cannot make this call")
		}
		return h(w, r, p)
	}}
}

// mayCall asks again who makes a call. Everything after it takes the account,
// the computer and the session from p, and never from the call.
func mayCall(need spec.Auth, p *accessdomain.Principal) bool {
	switch need {
	case spec.AuthKeyHelper:
		return p == nil // its statement says who it is
	case spec.AuthSession:
		return p != nil && p.Role == accessdomain.RoleSession && p.Owner != "" && p.MachineID != "" && p.SessionID != ""
	case spec.AuthOwner:
		return p != nil && p.Person() && p.Owner != ""
	}
	return false
}

type keyCalls struct{ s *keyuse.Service }

// decodeKeys reads a call's body and leaves it there to be read again, by the
// handler after the guard.
func decodeKeys(r *http.Request, v any) error {
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxKeyBody+1))
	if err != nil {
		return kernel.Invalid("the request body could not be read")
	}
	if len(raw) > maxKeyBody {
		return kernel.Invalid("the request body is too large for a call about keys")
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	err = decode(r, v)
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return err
}

// guard lets a helper in by its signed statement about the request the path
// names.
func (k keyCalls) guard(r *http.Request, e spec.Endpoint) (*accessdomain.Principal, error) {
	op, ok := map[string]string{"key-check": keywire.OpCheck, "key-end": keywire.OpEnd}[e.Name]
	if !ok {
		return nil, kernel.Forbidden("this credential cannot make this call")
	}
	var in keywire.Post
	if err := decodeKeys(r, &in); err != nil {
		return nil, err
	}
	return nil, k.s.CheckSigned(r.Context(), op, r.PathValue("id"), in.Statement, in.Sig)
}

func keyAgent(p *accessdomain.Principal) keyuse.Agent {
	return keyuse.Agent{Owner: p.Owner, MachineID: p.MachineID, SessionID: p.SessionID}
}

func keyPerson(p *accessdomain.Principal) keyuse.Person {
	return keyuse.Person{Owner: p.Owner, SignIn: p.SignIn()}
}

func (k keyCalls) context(w http.ResponseWriter, _ *http.Request, p *accessdomain.Principal) error {
	return ok(w, k.s.Context(keyAgent(p)))
}

func (k keyCalls) pair(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in keywire.Post
	if err := decodeKeys(r, &in); err != nil {
		return err
	}
	out, err := k.s.PairHelper(r.Context(), keyAgent(p), in.Statement, in.Sig)
	return reply(w, specmap.KeyWarnedToSpec(out), err)
}

func (k keyCalls) helpers(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	out, err := k.s.Helpers(r.Context(), p.Owner)
	return reply(w, specmap.KeyHelperListToSpec(out), err)
}

func (k keyCalls) approve(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.Approve
	if err := decodeKeys(r, &in); err != nil {
		return err
	}
	out, err := k.s.Approve(r.Context(), keyPerson(p), r.PathValue("machine"), specmap.KeyApprovalFromSpec(in))
	return reply(w, specmap.KeyWarnedToSpec(out), err)
}

func (k keyCalls) block(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.KeyHelperBlock
	if err := decodeKeys(r, &in); err != nil {
		return err
	}
	state, err := k.s.Block(r.Context(), p.Owner, r.PathValue("machine"), in.Helper)
	return reply(w, specmap.KeyStateToSpec(state), err)
}

func (k keyCalls) remove(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	state, err := k.s.RemoveHelper(r.Context(), p.Owner, r.PathValue("machine"))
	return reply(w, specmap.KeyStateToSpec(state), err)
}

func (k keyCalls) ask(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in keywire.Post
	if err := decodeKeys(r, &in); err != nil {
		return err
	}
	out, err := k.s.Ask(r.Context(), keyAgent(p), in.Request, in.Sig)
	return reply(w, specmap.KeyWarnedToSpec(out), err)
}

func (k keyCalls) requests(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	out, err := k.s.Requests(r.Context(), keyPerson(p))
	return reply(w, specmap.KeyRequestListToSpec(out), err)
}

func (k keyCalls) request(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	out, err := k.s.Request(r.Context(), keyPerson(p), r.PathValue("id"))
	return reply(w, specmap.KeyRequestRowToSpec(out), err)
}

func (k keyCalls) answer(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.Answer
	if err := decodeKeys(r, &in); err != nil {
		return err
	}
	state, err := k.s.Answer(r.Context(), keyPerson(p), r.PathValue("id"), specmap.KeyAnswerFromSpec(in))
	return reply(w, specmap.KeyStateToSpec(state), err)
}

func (k keyCalls) refuse(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	state, err := k.s.Refuse(r.Context(), p.Owner, r.PathValue("id"))
	return reply(w, specmap.KeyStateToSpec(state), err)
}

func (k keyCalls) stop(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	state, err := k.s.Stop(r.Context(), p.Owner, r.PathValue("id"))
	return reply(w, specmap.KeyStateToSpec(state), err)
}

func (k keyCalls) check(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	return k.report(w, r, k.s.Check)
}

func (k keyCalls) end(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	return k.report(w, r, k.s.End)
}

func (keyCalls) report(w http.ResponseWriter, r *http.Request, call func(ctx context.Context, id, statement, sig string) (keywire.State, error)) error {
	var in keywire.Post
	if err := decodeKeys(r, &in); err != nil {
		return err
	}
	out, err := call(r.Context(), r.PathValue("id"), in.Statement, in.Sig)
	return reply(w, out, err)
}
