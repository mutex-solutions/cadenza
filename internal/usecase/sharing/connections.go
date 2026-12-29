package sharing

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/ipkey"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
)

// Connecting a server to a Public source by code, with no pasted keys.
// Server A asks; Public source B shows the same code to its signed-in owner,
// who confirms; B mints a key for A's copies and hands it to A once.
// Requests live ten minutes in memory on each side: nobody types or sees a key.

// ConnectionTTL is how long a connection code can be confirmed.
const ConnectionTTL = 10 * time.Minute

// Connection statuses, as A's poll and B's request answer them.
const (
	ConnPending   = "pending"
	ConnConnected = "connected"
	ConnDenied    = "denied"
	ConnExpired   = "expired"
	// connApproving is a request being confirmed right now; polls see pending.
	connApproving = "approving"
	// connUnfinished is a connection A started that can't finish: the source
	// gave its key in an answer that never arrived, or forgot the request.
	connUnfinished = "unfinished"
)

// connRequest is a request B holds for A.
type connRequest struct {
	id, code, secretHash, name, from string
	network                          string // ipkey.Network of from
	created                          time.Time
	status                           string
	owner                            kernel.OwnerID
	token, account                   string
	claimed                          bool
	// settled says that nobody waits for it any more, and that it isn't counted.
	settled bool
}

// connStart is a connection A started and polls B about.
type connStart struct {
	id, owner         string
	webURL, apiURL    string
	requestID, secret string
	code, confirmURL  string
	name              string
	expires           time.Time
	status, hostID    string
	// asking is set while one check asks the source: the key comes once, so
	// a second check at the same moment waits for the first one's answer.
	asking bool
}

type connections struct {
	mu        sync.Mutex
	nextPrune time.Time
	byCode    map[string]*connRequest
	requests  map[string]*connRequest // by id, on B
	// byAge are the requests whose time was not over yet, the oldest first, and
	// over those nobody waits for any more. Both may name one that is gone.
	byAge, over []*connRequest
	waiting     map[string]int        // how many a network waits for
	starts      map[string]*connStart // by id, on A
}

func (s *Service) conns() *connections {
	s.connOnce.Do(func() {
		s.connState = &connections{
			requests: map[string]*connRequest{}, byCode: map[string]*connRequest{}, starts: map[string]*connStart{},
			waiting: map[string]int{},
		}
	})
	return s.connState
}

// ConnectionRequestOutput is what B answers A: the code to show, the secret to
// poll with, and the page the owner confirms on.
type ConnectionRequestOutput struct {
	ID         string
	Code       string
	Secret     string
	Expires    time.Time
	ConfirmURL string
}

// RequestConnection is B receiving a request from server name at address from.
func (s *Service) RequestConnection(_ context.Context, name, from string, local bool) (ConnectionRequestOutput, error) {
	if local {
		return ConnectionRequestOutput{}, kernel.Conflict("this server is in Local mode, so it can't hold copies for other servers").
			WithFix("connect a Public server, such as Cadenza Hosted")
	}
	name = textform.Compose(kernel.ShortName(strings.TrimSpace(name)))
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return ConnectionRequestOutput{}, kernel.Invalid("the server's name must be 1-120 characters")
	}
	name = textform.Compose(sharingdomain.ConnectionName(name, from))
	secret := kernel.NewSecret("")
	now := s.d.Clock.Now()
	r := &connRequest{id: kernel.NewID("cr"), code: accessdomain.NewCode(accessdomain.LongCode), secretHash: kernel.HashSecret(secret),
		name: name, from: from, network: ipkey.Network(from), created: now, status: ConnPending}
	c := s.conns()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prune(now)
	if !c.roomForRequest(r.network, now) {
		return ConnectionRequestOutput{}, errTooManyConnecting()
	}
	for c.byCode[r.code] != nil {
		r.code = accessdomain.NewCode(accessdomain.LongCode)
	}
	c.add(r)
	return ConnectionRequestOutput{ID: r.id, Code: r.code, Secret: secret, Expires: now.Add(ConnectionTTL),
		ConfirmURL: strings.TrimRight(s.d.WebURL(), "/") + "/connect?code=" + r.code}, nil
}

// ConnectionPollOutput is B's answer to A's poll: the key once, when confirmed.
type ConnectionPollOutput struct {
	Status  string
	Token   string
	Account string
}

// PollConnection is A asking B whether its request was confirmed.
func (s *Service) PollConnection(_ context.Context, id, secret string) (ConnectionPollOutput, error) {
	c := s.conns()
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.requests[id]
	if !ok || !kernel.SecretEqual(r.secretHash, kernel.HashSecret(secret)) {
		return ConnectionPollOutput{}, kernel.NotFound("no connection request %s", id)
	}
	now := s.d.Clock.Now()
	if r.status == ConnPending && now.After(r.created.Add(ConnectionTTL)) {
		r.status = ConnExpired
	}
	out := ConnectionPollOutput{Status: r.status}
	if r.status == connApproving {
		out.Status = ConnPending
	}
	if r.status == ConnConnected && !r.claimed {
		out.Token, out.Account, r.claimed, r.token = r.token, r.account, true, ""
	}
	c.changed(r, now)
	return out, nil
}

// PendingConnection is what B's confirm page shows for a code.
type PendingConnection struct {
	Name    string
	From    string
	Created time.Time
	Expires time.Time
}

// PendingConnectionByCode looks up a request for its confirm page.
func (s *Service) PendingConnectionByCode(_ context.Context, code string) (PendingConnection, error) {
	r, err := s.pendingByCode(code)
	if err != nil {
		return PendingConnection{}, err
	}
	return PendingConnection{Name: r.name, From: r.from, Created: r.created, Expires: r.created.Add(ConnectionTTL)}, nil
}

func (s *Service) pendingByCode(code string) (*connRequest, error) {
	code = accessdomain.NormalizeCode(code)
	c := s.conns()
	c.mu.Lock()
	defer c.mu.Unlock()
	now := s.d.Clock.Now()
	if r := c.byCode[code]; r != nil && r.status == ConnPending && now.Before(r.created.Add(ConnectionTTL)) {
		return r, nil
	}
	return nil, kernel.NotFound("no server is waiting with code %s", code).WithFix("check the code on the other server; codes last 10 minutes")
}

// ApproveConnection is B's owner confirming the code: it mints a key scoped to
// the copies this connection makes, named after the server.
func (s *Service) ApproveConnection(ctx context.Context, owner kernel.OwnerID, account, code string) (string, error) {
	r, err := s.pendingByCode(code)
	if err != nil {
		return "", err
	}
	// Claim the request before minting, so two approvals make one key.
	c := s.conns()
	c.mu.Lock()
	if r.status != ConnPending || r.settled {
		c.mu.Unlock()
		return "", kernel.NotFound("no server is waiting with code %s", code)
	}
	r.status = connApproving
	c.mu.Unlock()
	// A server's name may be longer than a key's label, which can be renamed.
	key, err := s.AddHostKey(ctx, owner, kernel.ClipChars(r.name, sharingdomain.MaxHostKeyLabel))
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		r.status = ConnPending
		c.changed(r, s.d.Clock.Now())
		return "", err
	}
	r.status, r.owner, r.token, r.account = ConnConnected, owner, key.Key, account
	return r.name, nil
}

// DenyConnection is B's owner refusing the code.
func (s *Service) DenyConnection(_ context.Context, code string) error {
	r, err := s.pendingByCode(code)
	if err != nil {
		return err
	}
	c := s.conns()
	c.mu.Lock()
	r.status = ConnDenied
	c.changed(r, s.d.Clock.Now())
	c.mu.Unlock()
	return nil
}

// StartConnectionOutput is what A's owner sees: the code and where to confirm.
type StartConnectionOutput struct {
	ID         string
	Code       string
	ConfirmURL string
	Expires    time.Time
	Status     string
	HostID     string
}

// StartConnection is A asking the Public source at webURL to hold its copies.
func (s *Service) StartConnection(ctx context.Context, owner kernel.OwnerID, webURL, name string) (StartConnectionOutput, error) {
	if s.d.Connector == nil {
		return StartConnectionOutput{}, kernel.Unavailable("this server can't connect to other servers")
	}
	webURL = strings.TrimRight(strings.TrimSpace(webURL), "/")
	if !strings.Contains(webURL, "://") {
		webURL = "https://" + webURL
	}
	if err := s.checkHosted(webURL); err != nil {
		return StartConnectionOutput{}, err
	}
	api, err := s.d.Connector.ResolveAPI(ctx, webURL)
	if err != nil {
		return StartConnectionOutput{}, err
	}
	if err := s.checkHosted(api); err != nil {
		return StartConnectionOutput{}, err
	}
	api, err = sharingdomain.HostURL(api, s.d.AllowLoopback)
	if err != nil {
		return StartConnectionOutput{}, err
	}
	c := s.conns()
	if !c.mayStart(string(owner), s.d.Clock.Now()) { // before the source is asked for nothing
		return StartConnectionOutput{}, errTooManyConnecting()
	}
	req, err := s.d.Connector.RequestConnection(ctx, api, name)
	if err != nil {
		return StartConnectionOutput{}, err
	}
	// A connection keeps just a few short strings and a confirmation link.
	const maxStartBytes = 16 << 10
	if len(req.ID)+len(req.Code)+len(req.Secret)+len(req.ConfirmURL)+len(api)+len(webURL) > maxStartBytes {
		return StartConnectionOutput{}, kernel.Unavailable("the source sent too large a connection answer")
	}
	// The source says itself when its code is over. Its clock and this one can
	// differ, so its moment isn't compared with this server's.
	req.Expires = s.d.Clock.Now().Add(ConnectionTTL)
	// The request landed here: the address, whatever it is called, is this server.
	c.mu.Lock()
	local, self := c.requests[req.ID]
	if self {
		c.remove(local)
	}
	c.mu.Unlock()
	if self {
		return StartConnectionOutput{}, kernel.Invalid("that's this server").
			WithFix("type the address of another source, such as Cadenza Hosted")
	}
	if !webPage(req.ConfirmURL) {
		return StartConnectionOutput{}, kernel.Invalid("%s did not say where to confirm the connection", hostName(webURL)).
			WithFix("check the address, or ask the admin of that server to look at its web address")
	}
	st := &connStart{id: kernel.NewID("cs"), owner: string(owner), webURL: webURL, apiURL: api, requestID: req.ID,
		secret: req.Secret, code: req.Code, confirmURL: req.ConfirmURL, name: hostName(webURL), expires: req.Expires,
		status: ConnPending}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := s.d.Clock.Now()
	c.prune(now)
	if !c.roomForStart(st.owner, now) {
		return StartConnectionOutput{}, errTooManyConnecting()
	}
	c.starts[st.id] = st
	return st.view(), nil
}

// maxConfirmURL bounds the address of the page to confirm on.
const maxConfirmURL = 2000

// webPage says whether raw, another server's word, is a page a browser opens.
func webPage(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && len(raw) <= maxConfirmURL && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

// ConnectionStatus is A checking on a connection it started; once confirmed it
// adds the source as a share host that this server publishes to.
func (s *Service) ConnectionStatus(ctx context.Context, owner kernel.OwnerID, id string) (StartConnectionOutput, error) {
	c := s.conns()
	c.mu.Lock()
	st, ok := c.starts[id]
	if !ok || st.owner != string(owner) {
		c.mu.Unlock()
		return StartConnectionOutput{}, kernel.NotFound("no connection %s", id).WithFix("start connecting again")
	}
	if st.status == ConnPending && s.d.Clock.Now().After(st.expires) {
		st.status = ConnExpired
	}
	if st.status == connUnfinished {
		c.mu.Unlock()
		return StartConnectionOutput{}, errUnfinished(st.name)
	}
	if st.status != ConnPending || st.asking {
		v := st.view()
		c.mu.Unlock()
		return v, nil
	}
	st.asking = true
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		st.asking = false
		c.mu.Unlock()
	}()
	leave, err := s.asking.enter(ctx, owner)
	if err != nil {
		if kernel.Is(err, kernel.KindRateLimited) {
			c.mu.Lock()
			defer c.mu.Unlock()
			return st.view(), nil
		}
		return StartConnectionOutput{}, err
	}
	defer leave()
	poll, err := s.d.Connector.PollConnection(ctx, st.apiURL, st.requestID, st.secret)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && poll.Status == ConnConnected && poll.Token == "" {
		c.mu.Lock()
		st.status = connUnfinished
		c.mu.Unlock()
		return StartConnectionOutput{}, errUnfinished(st.name)
	}
	if err != nil {
		return StartConnectionOutput{}, err
	}
	return s.answered(ctx, owner, st, poll)
}

// answered records what the source said of a connection A started.
func (s *Service) answered(ctx context.Context, owner kernel.OwnerID, st *connStart, poll ConnectionPollOutput) (StartConnectionOutput, error) {
	c := s.conns()
	switch poll.Status {
	case ConnConnected:
		h, err := s.AddHost(ctx, owner, ShareHostInput{Name: st.name, URL: st.apiURL, Key: poll.Token})
		if err != nil {
			return StartConnectionOutput{}, err
		}
		if _, err := s.SetHost(ctx, owner, h.ID, ShareHostSettings{Publishes: ptr(true)}); err != nil {
			return StartConnectionOutput{}, err
		}
		c.mu.Lock()
		st.status, st.hostID = ConnConnected, h.ID
		c.mu.Unlock()
	case ConnDenied, ConnExpired:
		c.mu.Lock()
		st.status = poll.Status
		c.mu.Unlock()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return st.view(), nil
}

// errUnfinished ends a connection that can't finish, in words about what to
// do: people never see keys or request numbers.
func errUnfinished(name string) error {
	return kernel.Conflict("connecting to %s did not finish", name).WithFix("start connecting again")
}

func (st *connStart) view() StartConnectionOutput {
	return StartConnectionOutput{ID: st.id, Code: st.code, ConfirmURL: st.confirmURL, Expires: st.expires, Status: st.status, HostID: st.hostID}
}

// prune is called with mu held.
func (c *connections) prune(now time.Time) {
	if now.Before(c.nextPrune) {
		return
	}
	c.nextPrune = now.Add(time.Minute)
	for _, r := range c.requests {
		if now.After(r.created.Add(2 * ConnectionTTL)) {
			c.remove(r)
		}
	}
	c.over = slices.DeleteFunc(c.over, func(r *connRequest) bool { return c.requests[r.id] != r })
	for id, st := range c.starts {
		if now.After(st.expires.Add(ConnectionTTL)) {
			delete(c.starts, id)
		}
	}
}

// hostName names a connected source after its address: "Cadenza Hosted" for
// the hosted service, else its host name.
func hostName(webURL string) string {
	host := hostOf(webURL)
	if isHosted(host) {
		return "Cadenza Hosted"
	}
	return host
}

// hostOf is the host of a web address.
func hostOf(webURL string) string {
	if _, rest, ok := strings.Cut(webURL, "://"); ok {
		webURL = rest
	}
	host, _, _ := strings.Cut(webURL, "/")
	return host
}

func ptr[T any](v T) *T { return &v }
