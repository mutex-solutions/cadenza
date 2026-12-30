//go:build linux || darwin

package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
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

// Signed operations have no bearer token, redirects, retries or diagnostics.
func (k *keyAgent) statement(ctx context.Context, s w.Statement) (w.State, bool) {
	state, _, ok := k.say(ctx, s)
	return state, ok
}

// inUse asks how the request of a key that is in use stands. A server that no
// longer knows the request, as after its account was deleted, says that this
// computer didn't sign for it: that stops the key like a Stop.
func (k *keyAgent) inUse(ctx context.Context, id string) (w.State, bool) {
	state, unknown, ok := k.say(ctx, w.Statement{ID: id, Op: w.OpCheck})
	if unknown {
		return w.State{ID: id, State: w.Closed, Result: w.Stopped}, true
	}
	return state, ok
}

// say makes a signed call. unknown is the server's own word that it knows no
// such request of this computer. Whatever else isn't an answer is none: a
// proxy's page, an outage, any other error.
func (k *keyAgent) say(ctx context.Context, s w.Statement) (state w.State, unknown, ok bool) {
	s.Helper = k.identity.ID()
	s.At = k.clock.Now().Unix()
	b := w.EncodeStatement(s)
	if _, e := w.ParseStatement(b); e != nil || !validKeyID(s.ID) {
		return w.State{}, false, false
	}
	post := w.Post{Statement: string(b), Sig: w.Base64(k.identity.Sign(w.PrefixStatement, b))}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(post) != nil {
		return w.State{}, false, false
	}
	ep, known := spec.LookupKey("key-" + s.Op)
	if !known {
		return w.State{}, false, false
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, ep.Method, k.server+strings.Replace(ep.Path, "{id}", s.ID, 1), &buf)
	if e != nil {
		return w.State{}, false, false
	}
	req.Header.Set("Content-Type", "application/json")
	req.GetBody = nil
	client := *k.a.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, e := client.Do(req)
	if e != nil {
		return w.State{}, false, false
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden {
		var said spec.Error
		read := json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&said) == nil
		return w.State{}, read && said.Error.Kind == string(kernel.KindForbidden) && said.Error.Reason == kernel.ReasonBadSignature, false
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&state) != nil || state.ID != s.ID {
		return w.State{}, false, false
	}
	return state, false, true
}

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func validKeyID(s string) bool { return idPattern.MatchString(s) }
func (k *keyAgent) end(ctx context.Context, id, reason string) {
	k.statement(context.WithoutCancel(ctx), w.Statement{Op: w.OpEnd, ID: id, Reason: reason})
}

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
	if a.do(ctx, cfg.Server, "key-context", nil, nil, m, nil, &c) != nil || c.Server != cfg.Server || c.Machine != cfg.MachineID || c.Account == "" {
		return nil, a.keyError("no key: offline")
	}
	k, e := a.localIdentity(c, m)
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
	if e != nil || cl.server != cfg.Server || cl.machineKey != m {
		return nil, a.keyError("no key: offline")
	}
	k.c = cl
	k.path = filepath.Join(k.dir, keyHash(cl.sess.Agent, cl.sess.ID, args.Plan.Name))
	if len(k.path) > 103 {
		return nil, a.keyError("Home path too long for the key socket.")
	}
	return k, nil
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
			return a.keyError("no key: offline")
		}
		state = reply.State
	} else {
		var reply w.Status
		if a.do(ctx, c.Server, "key-status", nil, nil, m, nil, &reply) != nil {
			return a.keyError("no key: offline")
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

func (a *App) localIdentity(c w.Context, m string) (*keyAgent, error) {
	root, e := a.configDir()
	if e != nil {
		return nil, a.keyError("no key: lost")
	}
	dir := filepath.Join(root, "agents", keyHash(c.Server, c.Account, c.Machine))
	if os.MkdirAll(dir, 0700) != nil {
		return nil, a.keyError("no key: lost")
	}
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, a.keyError("no key: lost")
	}
	id, e := pairing.Load(dir, strconv.Itoa(os.Getuid()))
	if e != nil {
		return nil, a.keyError("no key: lost")
	}
	k := &keyAgent{a: a, server: c.Server, dir: dir, machine: sha256.Sum256([]byte(m)), identity: id, clock: sleepclock.NewClock(), login: info}
	return k, nil
}
