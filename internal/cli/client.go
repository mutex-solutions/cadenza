package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Timeouts: JSON calls get a per-call context deadline, while file transfers
// have no total cap: they end when no byte moves (transfer.Client). Connections
// still fail on a dead dial or TLS handshake. responseHeaderTimeout covers the
// longest wait after an upload (uploadAnswer): it begins when the whole file is
// handed to the network, which may still hold megabytes of it.
const (
	maxAnswerBytes        = 16 << 20
	apiCallTimeout        = 60 * time.Second
	dialTimeout           = 10 * time.Second
	tlsHandshakeTimeout   = 10 * time.Second
	responseHeaderTimeout = 10 * time.Minute
)

// newHTTPClient returns the CLI's HTTP client: no total timeout, because a
// large video upload or download may take many minutes.
func newHTTPClient() *http.Client {
	rt, ok := http.DefaultTransport.(*http.Transport)
	var tr *http.Transport
	if ok {
		tr = rt.Clone()
	} else {
		tr = &http.Transport{}
	}
	dialer := &net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}
	tr.DialContext = dialer.DialContext
	tr.TLSHandshakeTimeout = tlsHandshakeTimeout
	tr.ResponseHeaderTimeout = responseHeaderTimeout
	return &http.Client{Transport: tr, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("%w: stopped after 10 redirects", errRedirected)
		}
		first, last := via[0].URL, via[len(via)-1].URL
		if last.Scheme == "https" && req.URL.Scheme != "https" {
			return fmt.Errorf("%w: refusing to redirect from HTTPS to %s", errRedirected, req.URL.Scheme)
		}
		if req.URL.User != nil || !strings.EqualFold(req.URL.Hostname(), first.Hostname()) || !sameOrSecured(first, req.URL) {
			return fmt.Errorf("%w: refusing a redirect to a different origin", errRedirected)
		}
		return nil
	}}
}

// errRedirected is a redirect the CLI doesn't follow, such as to a sign-in
// page on another host. A Cadenza server sends none.
var errRedirected = errors.New("redirected")

// sameOrSecured reports whether to has the scheme and port of from, or is
// what a proxy sends plain HTTP to: HTTPS, both on their usual ports.
func sameOrSecured(from, to *url.URL) bool {
	if from.Scheme == to.Scheme {
		return usualPort(from) == usualPort(to)
	}
	return from.Scheme == "http" && to.Scheme == "https" && usualPort(from) == "80" && usualPort(to) == "443"
}

// usualPort is the port u names, or the one its scheme stands for.
func usualPort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

// foreignAnswer is an answer that is not the server's own, such as a proxy's
// sign-in page.
type foreignAnswer struct {
	server string
	err    *kernel.Error
}

func (f *foreignAnswer) Error() string { return f.err.Error() }
func (f *foreignAnswer) Unwrap() error { return f.err }

// client calls the server as one agent session.
type client struct {
	a            *App
	server       string
	machineKey   string
	sess         agentSession
	sessionKey   string
	capabilities *spec.Version
	// sent are the files of the post being made, for uploading them again.
	sent []prepared
	// filled is the template of the post being made, if the server gave it.
	filled spec.TemplateInfo
	// ready, if set, gets an answer whose files are saved before it is marked
	// as picked up.
	ready mcptools.Ready
	// within bounds how long a pick-up is made again; 0 is as long as a wait.
	within time.Duration
}

// agentClient loads the pairing and the agent session's key, minting one if
// this session has none yet.
func (a *App) agentClient(ctx context.Context, f *flags) (*client, error) {
	cfg, mk, err := a.loadConfig(f.str("server"))
	if err != nil {
		return nil, err
	}
	sess, err := a.resolveSession(f)
	if err != nil {
		return nil, err
	}
	c := &client{a: a, server: cfg.Server, machineKey: mk, sess: sess,
		sessionKey: a.loadSessionKey(cfg.Server, sess.Agent, sess.ID)}
	if c.sessionKey == "" {
		if _, err := c.renew(ctx); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// renew replaces a session key that is missing or refused. A new key ends the
// one before it, so commands of one session take turns: the first gets a new
// key, the others find it saved.
func (c *client) renew(ctx context.Context) (minted bool, err error) {
	unlock, err := c.a.lockSessionKey(ctx, c.server, c.sess.Agent, c.sess.ID)
	if err != nil {
		return false, err
	}
	defer unlock()
	if saved := c.a.loadSessionKey(c.server, c.sess.Agent, c.sess.ID); saved != "" && saved != c.sessionKey {
		c.sessionKey = saved
		return false, nil
	}
	return true, c.mint(ctx)
}

// mint gets a new key for this agent session using the machine key. When
// the key cannot be saved, the run continues with it in memory and says so.
func (c *client) mint(ctx context.Context) error {
	var out spec.SessionKeyOutput
	in := spec.SessionKeyInput{Agent: c.sess.Agent, AgentSessionID: c.sess.ID, Cwd: c.a.Cwd, Repo: gitRemote(c.a.Cwd)}
	if err := c.a.do(ctx, c.server, "session-key", nil, nil, c.machineKey, in, &out); err != nil {
		return err
	}
	c.sessionKey = out.SessionKey
	c.a.keepOwnKey(c)
	if err := c.a.saveSessionKey(c.server, c.sess.Agent, c.sess.ID, out.SessionKey); err != nil {
		c.a.tell("cadenza: could not save the session key: %v; this run uses it in memory\n", err)
	}
	return nil
}

// call makes an API call as the session. An expired or replaced session key
// is renewed automatically, with a new key at most once; a session the person
// revoked gets no new key, and the server's refusal is the error.
func (c *client) call(ctx context.Context, name string, params map[string]string, query url.Values, in, out any) error {
	err := c.a.do(ctx, c.server, name, params, query, c.sessionKey, in, out)
	for minted := false; !minted && kernel.Is(err, kernel.KindUnauthorized); {
		var rerr error
		if minted, rerr = c.renew(ctx); rerr != nil {
			return rerr
		}
		err = c.a.do(ctx, c.server, name, params, query, c.sessionKey, in, out)
	}
	return err
}

// do performs one call described by the spec endpoint name.
func (a *App) do(ctx context.Context, server, name string, params map[string]string, query url.Values, token string, in, out any) error {
	e, ok := a.endpoint(name)
	if !ok {
		return kernel.Internal(nil, "unknown endpoint %s", name)
	}
	a.lastServer.Store(server)
	path := e.Path
	for k, v := range params {
		path = strings.ReplaceAll(path, "{"+k+"}", url.PathEscape(v))
	}
	u := server + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	callCtx, cancel := context.WithTimeout(ctx, apiCallTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, e.Method, u, body)
	if err != nil {
		return kernel.Invalid("bad server URL %q", server).WithFix("run `cadenza login <server-url>` again")
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if prior, ok := ctx.Value(priorMCPRetry{}).(string); ok && name == "post" {
		req.Header.Set(spec.HeaderMCPRetry, prior)
	}
	req.Header.Set("User-Agent", "cadenza-cli/"+a.Version)
	req, sent := watchSent(req)
	res, err := a.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, errRedirected) {
			return maybeStored(badAnswer(server), name, params)
		}
		return noAnswer(err, server, sent.Load(), name, params)
	}
	defer res.Body.Close()
	if history, ok := out.(*artifactRead); ok && res.StatusCode < 300 {
		if !history.read(res.Body) {
			return badAnswer(server)
		}
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswerBytes))
	if err != nil {
		return lost(kernel.Unavailable("reading the server's answer failed: %v", err), name, params)
	}
	if res.StatusCode >= 300 {
		var se spec.Error
		if json.Unmarshal(raw, &se) == nil && se.Error.Kind != "" {
			ke := saidByServer(se.Error, name, params)
			return a.explainNewer(ke, res.Header.Get(spec.HeaderServerVersion))
		}
		if res.StatusCode == http.StatusTooManyRequests {
			// A proxy in front of the server (Cloudflare) limits too.
			return kernel.RateLimited(retryAfter(res.Header.Get("Retry-After")))
		}
		if res.StatusCode >= 500 {
			return lost(kernel.Unavailable("the server answered %d", res.StatusCode).WithFix("check that %s is a Cadenza server", server), name, params)
		}
		return maybeStored(&foreignAnswer{server, kernel.Invalid("the server answered %d, which is not a Cadenza error", res.StatusCode).
			WithFix("check that %s is a Cadenza server", server)}, name, params)
	}
	return maybeStored(decodeAnswer(server, raw, out), name, params)
}

// saidByServer is the server's own error. One whose database went away while
// it stored something is like a lost answer.
func saidByServer(e spec.ErrorBody, name string, params map[string]string) *kernel.Error {
	ke := &kernel.Error{Kind: kernel.Kind(e.Kind), Msg: e.Message, Fix: e.Fix, Reason: e.Reason, Free: e.Free,
		RetryAfter: time.Duration(e.RetryAfter) * time.Second}
	if ke.Reason == kernel.ReasonDatabaseAwayUnsure {
		return lost(ke, name, params)
	}
	return ke
}

// The server has an answer to every call, {} when there is nothing to say.
func decodeAnswer(server string, raw []byte, out any) error {
	if out == nil {
		out = &json.RawMessage{}
	}
	if json.Unmarshal(raw, out) != nil {
		if len(bytes.TrimSpace(raw)) == 0 {
			return notCadenzas(server) // a server or a proxy that is stopping, not a page
		}
		return badAnswer(server)
	}
	return nil
}

func badAnswer(server string) error { return &foreignAnswer{server, notCadenzas(server)} }

func notCadenzas(server string) *kernel.Error {
	return kernel.Unavailable("the answer from %s is not Cadenza's", server).WithFix("check that %s is a Cadenza server", server)
}

// retryAfter reads a Retry-After header given in seconds; a missing or
// unreadable one means a minute.
func retryAfter(h string) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(h))
	if err != nil || n < 0 {
		return time.Minute
	}
	return time.Duration(min(n, longestWait)) * time.Second
}

// longestWait is a day in seconds: no server means more, and a larger number
// would not even fit into a time.
const longestWait = 24 * 60 * 60
