package permit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	callTimeout = 5 * time.Second
	maxAnswer   = 8 << 10 // the longest real one has 2,880 letters of sealed key
	maxResult   = 32
)

// Where a request stands, in the server's words.
const (
	stateWaiting  = "waiting"
	stateSent     = "sent"
	stateLive     = "live"
	stateStopping = "stopping"
	stateClosed   = "closed"
)

var errAnswer = errors.New("the server's answer is not one to a key request")

type relay struct {
	id keyhelper.Identity
	hc http.Client
}

// New speaks to the server id is paired with at the time of each call, as hc
// would, but over HTTP/1.1. It follows no redirect and keeps no cookie.
func New(id keyhelper.Identity, hc *http.Client) keyhelper.Relay {
	own := *hc
	own.Jar = nil
	own.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	own.Transport = http1(hc.Transport)
	return &relay{id: id, hc: own}
}

// http1 is rt without HTTP/2. A call that runs out of time closes its HTTP/1.1
// connection. Over HTTP/2 the next calls would use it again, even when it is
// dead, and a key that is allowed would stay paused.
func http1(rt http.RoundTripper) http.RoundTripper {
	if rt == nil {
		rt = http.DefaultTransport
	}
	t, ok := rt.(*http.Transport)
	if !ok {
		return rt
	}
	t = t.Clone()
	t.Protocols = new(http.Protocols)
	t.Protocols.SetHTTP1(true)
	if t.TLSClientConfig != nil {
		t.TLSClientConfig.NextProtos = nil // a client used before offers HTTP/2 here
	}
	return t
}

// Check asks whether the request may go on.
func (r *relay) Check(ctx context.Context, id string, uses, status int) (keyhelper.CheckReply, error) {
	return r.post(ctx, keywire.CheckPath(id), keywire.Statement{Op: keywire.OpCheck, ID: id, Uses: uses, Status: status})
}

// End reports that the request is over.
func (r *relay) End(ctx context.Context, id, reason string, uses, status int) error {
	reply, err := r.post(ctx, keywire.EndPath(id), keywire.Statement{Op: keywire.OpEnd, ID: id, Uses: uses, Status: status, Reason: reason})
	if err == nil && reply.State != stateClosed {
		return errAnswer
	}
	return err
}

// post signs what the helper says and sends it, once.
func (r *relay) post(ctx context.Context, path string, says keywire.Statement) (keyhelper.CheckReply, error) {
	server := r.id.Context().Server
	if !keywire.CanonicalHTTPS(server) { // also when it isn't paired
		return keyhelper.CheckReply{}, keyhelper.ErrNotHTTPS
	}
	says.Helper, says.At = r.id.ID(), time.Now().Unix()
	statement := keywire.EncodeStatement(says)
	body, err := json.Marshal(keywire.Post{Statement: string(statement), Sig: keywire.Base64(r.id.Sign(keywire.PrefixStatement, statement))})
	if err != nil {
		return keyhelper.CheckReply{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server+path, bytes.NewReader(body))
	if err != nil {
		return keyhelper.CheckReply{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.hc.Do(req)
	if err != nil {
		return keyhelper.CheckReply{}, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return readAnswer(resp.Body)
	case http.StatusNotFound:
		return keyhelper.CheckReply{}, keyhelper.ErrGone
	}
	return keyhelper.CheckReply{}, fmt.Errorf("the server answered with status %d", resp.StatusCode)
}

// readAnswer reads an answer of the server, which may be anything.
func readAnswer(body io.Reader) (keyhelper.CheckReply, error) {
	raw, err := io.ReadAll(io.LimitReader(body, maxAnswer+1))
	if err != nil {
		return keyhelper.CheckReply{}, err
	}
	var says keywire.State
	if len(raw) > maxAnswer || json.Unmarshal(raw, &says) != nil {
		return keyhelper.CheckReply{}, errAnswer
	}
	switch says.State {
	case stateWaiting, stateSent, stateLive, stateStopping:
		says.Result = ""
	case stateClosed:
		// It is shown in a terminal: no more than a word. What is closed stays
		// closed, whatever word came with it.
		if !isWord(says.Result) {
			says.Result = stateClosed
		}
	default:
		return keyhelper.CheckReply{}, errAnswer
	}
	reply := keyhelper.CheckReply{State: says.State, Result: says.Result}
	if says.State == stateLive && says.Sealed != "" {
		if reply.Sealed, err = keywire.FromBase64(says.Sealed); err != nil {
			return keyhelper.CheckReply{}, errAnswer
		}
	}
	return reply, nil
}

func isWord(s string) bool {
	return s != "" && len(s) <= maxResult && strings.Trim(s, "abcdefghijklmnopqrstuvwxyz_") == ""
}
