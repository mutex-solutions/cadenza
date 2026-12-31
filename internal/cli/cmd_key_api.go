//go:build linux || darwin

package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/memory"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/pairing"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/sleepclock"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

type keyAgent struct {
	a                 *App
	server, dir, path string
	late              lateWords
	others            sync.WaitGroup // what is said of the session's other keys
	machine           [32]byte
	identity          keylocal.Identity
	clock             keylocal.Clock
	c                 *client
	login             os.FileInfo
}

func keyHash(parts ...string) string {
	b, _ := json.Marshal(parts)
	return fmt.Sprintf("%x", sha256.Sum256(b))[:20]
}

// statement reports whether the server took it. Signed operations have no bearer token, redirects, retries or diagnostics.
func (k *keyAgent) statement(ctx context.Context, s w.Statement) bool { return k.say(ctx, s).ok }

// inUse asks how the request of a key that is in use stands. A server that no
// longer knows the request, as after its account was deleted, says that this
// computer didn't sign for it: that stops the key like a Stop.
func (k *keyAgent) inUse(ctx context.Context, id string) keyAnswer {
	said := k.say(ctx, w.Statement{ID: id, Op: w.OpCheck})
	if said.unknown {
		return keyAnswer{state: w.State{ID: id, State: w.Closed, Result: w.Stopped}, ok: true}
	}
	return said
}

// keyAnswer is what became of a signed call.
type keyAnswer struct {
	state   w.State
	ok      bool          // state is an answer
	unknown bool          // the server's own word that it knows no such request of this computer
	wait    time.Duration // it took no call, and takes the next one after this
	away    bool          // no word of the server's own: later it may be there
	reason  string        // why it refused, where that helps the agent
}

// final reports whether asking on is of no use. A server that is away may only
// be starting again.
func (a keyAnswer) final() bool { return !a.ok && !a.away && a.wait == 0 }

// longestQuiet is how long the helper asks nothing at the most, whatever the
// server says: Stop is only heard by asking.
const longestQuiet = 2 * time.Minute

// say makes a signed call. What the server didn't say itself is no answer: an
// outage, one that was cut, a proxy's page.
func (k *keyAgent) say(ctx context.Context, s w.Statement) keyAnswer {
	s.Helper = k.identity.ID()
	s.At = k.clock.Now().Unix()
	b := w.EncodeStatement(s)
	if _, e := w.ParseStatement(b); e != nil || !validKeyID(s.ID) {
		return keyAnswer{}
	}
	post := w.Post{Statement: string(b), Sig: w.Base64(k.identity.Sign(w.PrefixStatement, b))}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(post) != nil {
		return keyAnswer{}
	}
	ep, known := spec.LookupKey("key-" + s.Op)
	if !known {
		return keyAnswer{}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, ep.Method, k.server+strings.Replace(ep.Path, "{id}", s.ID, 1), &buf)
	if e != nil {
		return keyAnswer{}
	}
	req.Header.Set("Content-Type", "application/json")
	req.GetBody = nil
	client := *k.a.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, e := client.Do(req)
	if e != nil {
		return keyAnswer{away: true}
	}
	defer resp.Body.Close()
	return readKeyAnswer(resp, s.ID)
}

// readKeyAnswer reads what a server says to a signed call about the request id.
func readKeyAnswer(resp *http.Response, id string) keyAnswer {
	body := json.NewDecoder(io.LimitReader(resp.Body, 65536))
	var said spec.Error
	switch {
	case resp.StatusCode == http.StatusOK:
		var state w.State
		if body.Decode(&state) != nil || state.ID != id {
			return keyAnswer{away: true}
		}
		return keyAnswer{state: state, ok: true}
	case resp.StatusCode == http.StatusTooManyRequests:
		return keyAnswer{wait: min(max(retryAfter(resp.Header.Get("Retry-After")), time.Second), longestQuiet)}
	case resp.StatusCode >= http.StatusInternalServerError:
		return keyAnswer{away: true}
	case body.Decode(&said) != nil || said.Error.Kind == "":
		return keyAnswer{away: true}
	case resp.StatusCode == http.StatusForbidden:
		return keyAnswer{unknown: said.Error.Kind == string(kernel.KindForbidden) && said.Error.Reason == kernel.ReasonBadSignature}
	case resp.StatusCode == http.StatusConflict && slices.Contains([]string{kernel.ReasonStartLimit, kernel.ReasonStale}, said.Error.Reason):
		return keyAnswer{reason: said.Error.Reason}
	}
	return keyAnswer{}
}

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func validKeyID(s string) bool { return idPattern.MatchString(s) }

func (k *keyAgent) loggedIn() bool {
	cfg, m, e := k.a.loadConfig(k.server)
	if e != nil || cfg.MachineID != k.identity.Context().Machine || sha256.Sum256([]byte(m)) != k.machine {
		return false
	}
	info, e := os.Stat(k.dir)
	return e == nil && os.SameFile(k.login, info) && pairing.StillHere(k.dir, k.identity)
}

func (a *App) keyAgent(ctx context.Context, args keyArgs) (*keyAgent, error) {
	cfg, m, e := a.loadConfig(args.flags.str("server"))
	if e != nil || !w.CanonicalHTTPS(cfg.Server) {
		return nil, a.keyError("no key: offline")
	}
	var c w.Context
	if e := a.do(ctx, cfg.Server, "key-context", nil, nil, m, nil, &c); e != nil {
		return nil, a.keyReadError(e)
	}
	if c.Server != cfg.Server || c.Machine != cfg.MachineID || c.Account == "" {
		return nil, a.keyError("no key: offline")
	}
	k, e := a.pairedIdentity(c, m, args.Op)
	if e != nil {
		return nil, e
	}
	if args.Op == "pair" || args.Op == "status" {
		return nil, k.status(ctx, m, c, args.Op == "pair")
	}
	if k.identity.Context() != c {
		return nil, a.keyError("Run cadenza key pair first.")
	}
	cl, e := a.agentClient(ctx, args.flags)
	if e != nil {
		return nil, a.keyReadError(e)
	}
	if cl.server != cfg.Server || cl.machineKey != m {
		return nil, a.keyError("no key: offline")
	}
	k.c = cl
	k.path = k.pathOf(args.Plan.Name)
	if len(k.path) > 103 {
		return nil, a.keyError("Home path too long for the key socket.")
	}
	return k, nil
}

// pairedIdentity is this computer's own identity. One that an older version paired
// is good only for pairing anew.
func (a *App) pairedIdentity(c w.Context, machine, op string) (*keyAgent, error) {
	k, e := a.localIdentity(c, machine)
	if e != nil || !pairing.Older(k.dir) {
		return k, e
	}
	if op != "pair" {
		return nil, a.keyError(olderPairing)
	}
	a.tell("This computer was paired under an older version of cadenza. It is paired anew: your human compares the eight words again.\n")
	return k, nil
}

const olderPairing = "This computer was paired under an older version of cadenza. Run cadenza key pair, then your human compares the eight words again on each phone and browser."

// pathOf is where the helper of this session's key of that name listens. Its lock
// lies beside it.
func (k *keyAgent) pathOf(name string) string {
	return filepath.Join(k.dir, keyHash(k.c.sess.Agent, k.c.sess.ID, name))
}

func (k *keyAgent) status(ctx context.Context, m string, c w.Context, pair bool) error {
	a := k.a
	state := ""
	if pair {
		s, e := k.identity.Pair(c)
		if e != nil {
			return a.keyError("no key: lost")
		}
		var reply spec.KeyState
		e = a.do(ctx, c.Server, "key-helper-pair", nil, nil, m, w.Post{Statement: string(s.Body), Sig: w.Base64(s.Sig)}, &reply)
		if kernel.HasReason(e, kernel.ReasonPaired) {
			return a.keyError("This computer is paired with another identity. Your human can remove it in Cadenza; then pair again.")
		}
		if kernel.HasReason(e, kernel.ReasonStale) {
			return k.refuse(kernel.ReasonStale)
		}
		if kernel.HasReason(e, kernel.ReasonNotPaired) {
			return a.keyError("Your human removed this computer. Sign it in again with cadenza login, then run cadenza key pair.")
		}
		if e != nil {
			return a.keyReadError(e)
		}
		state = reply.State
	} else {
		var reply w.Status
		if e := a.do(ctx, c.Server, "key-status", nil, nil, m, nil, &reply); e != nil {
			return a.keyReadError(e)
		}
		if reply.HelperID != "" && reply.HelperID != k.identity.ID() {
			return a.keyError("no key: lost")
		}
		state = reply.State
	}
	return k.showStatus(state, c)
}

func (k *keyAgent) showStatus(state string, c w.Context) error {
	a := k.a
	switch state {
	case w.Unpaired, w.Removed:
		return a.print(state)
	case w.New, w.Allowed, w.Blocked, w.NoMatch:
	default:
		return a.keyError("no key: offline")
	}
	_, words, e := pairing.Words(k.dir)
	if e != nil || k.identity.Context() != c {
		return a.keyError("Run cadenza key pair first.")
	}
	if err := a.print(state + " " + strings.Join(words[:], " ")); err != nil {
		return err
	}
	if mem, e := memory.New(w.MaxValue); e != nil {
		a.tell("Could not lock memory for keys.\n")
	} else {
		mem.Wipe()
	}
	return nil
}

// The clock a key's time is measured with. Tests move their own.
var keyClock = sleepclock.NewClock

func (a *App) localIdentity(c w.Context, m string) (*keyAgent, error) {
	root, e := a.configDir()
	if e != nil {
		return nil, a.keyError("no key: lost")
	}
	dir := filepath.Join(root, "agents", keyHash(c.Server, c.Account, c.Machine))
	if os.MkdirAll(dir, 0700) != nil {
		return nil, a.keyFolder(dir)
	}
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, a.keyError("no key: lost")
	}
	id, e := pairing.Load(dir, strconv.Itoa(os.Getuid()))
	if errors.Is(e, syscall.EROFS) || errors.Is(e, os.ErrPermission) {
		return nil, a.keyFolder(dir)
	}
	if e != nil {
		return nil, a.keyError("no key: lost")
	}
	k := &keyAgent{a: a, server: c.Server, dir: dir, machine: sha256.Sum256([]byte(m)), identity: id, clock: keyClock(), login: info}
	return k, nil
}
