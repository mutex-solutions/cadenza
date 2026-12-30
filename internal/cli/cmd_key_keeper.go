//go:build linux || darwin

package cli

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/keyfill"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/caller"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/memory"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

type keyPage interface {
	Prepare(bool) keyfill.Result
	Fill([][]byte, func() bool) keyfill.Result
}

type keeper struct {
	tree caller.Tree
	*keyAgent
	jobs                sync.WaitGroup
	slots               chan struct{}
	plan                w.Request
	files               launch.Files // of the plan, as they were when the person was asked
	page                keyPage
	values              [][]byte
	buffers             keyBuffers
	deadline, automatic time.Duration
	until, attempt      int64
	started             int // starts the server allowed; attempt also counts the others
	once                bool
	why                 endedBy                     // what ended the runs that still went on
	over                string                      // why a key for a time is put away before its time, if it is
	wait                time.Duration               // until the server takes another request
	notes               []string                    // for the agent, before anybody is asked
	filled              atomic.Pointer[w.Statement] // what was last reported of a page that something was written on
}

// keep asks for the key and stays with it. What it gives back is closed once
// the browser it filled has ended and its folder is gone, nil if there is none
// to remove.
func (k *keyAgent) keep(ctx context.Context, args keyArgs, c *net.UnixConn) (tidy <-chan struct{}) {
	h := &keeper{keyAgent: k, plan: args.Plan, slots: make(chan struct{}, 16)}
	defer h.buffers.wipe()
	if args.Op == "ask" && h.plan.Method != w.Fill {
		var ok bool
		if h.tree, ok = caller.Asking(c); !ok {
			keyWrite(c, keyReply{Error: keyNoTree})
			return nil
		}
		defer h.tree.Close()
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer h.jobs.Wait()
	defer func() { cancel(h.why) }()
	var port string
	h.plan.Keeps = false
	if h.plan.Method == w.Fill { // first of all: whatever fails from here on, its folder goes
		port, tidy = h.browser(ctx, args.Port)
	}
	if !h.room(args.Unlocked) {
		keyWrite(c, keyReply{Error: keyUnlocked})
		return tidy
	}
	if h.plan.Method == w.Fill {
		page, res := keyfill.Pin(ctx, port, h.plan)
		if page == nil {
			keyWrite(c, keyReply{Error: res.Reason, Fits: res.Fits})
			return tidy // the caller was told that it is removed, or nothing yet
		}
		defer page.Close()
		h.page = page
	}
	if h.plan.System, h.plan.Settings = false, false; h.plan.Method != w.Fill {
		files, err := launch.Look(h.plan)
		if err != nil {
			keyWrite(c, unknownProgram(err))
			return tidy
		}
		defer files.Close()
		h.files, h.plan.System, h.plan.Settings = files, launch.OnlySystem(h.plan.Program), files.Settings()
	}
	if len(h.notes) > 0 {
		keyWrite(c, keyReply{Notes: h.notes}) // whether the caller is gone shows while it waits
	}
	if failure := h.pickup(ctx, c); failure != "" {
		reply := keyReply{ID: h.plan.ID, Error: failure, Wait: h.wait}
		if h.plan.IsPasskey() && failure == w.Done {
			reply = keyReply{ID: h.plan.ID, SignedIn: true}
		}
		keyWrite(c, reply)
		return tidy
	}
	if h.once {
		h.only(ctx, c)
		return tidy
	}
	h.later(ctx, c)
	return tidy
}

// later takes the first command and listens for the agent's next ones.
func (h *keeper) later(ctx context.Context, c *net.UnixConn) {
	listener, e := net.ListenUnix("unix", &net.UnixAddr{Name: h.path, Net: "unix"})
	if e != nil {
		h.end(ctx, h.plan.ID, w.EndLost)
		return
	}
	listener.SetUnlinkOnClose(false)
	info, e := os.Lstat(h.path)
	if e != nil {
		_ = listener.Close()
		h.end(ctx, h.plan.ID, w.EndLost)
		return
	}
	defer removeSocket(h.path, info)
	defer listener.Close()
	if h.first(ctx, c) {
		return
	}
	_ = c.Close()
	h.serve(ctx, listener)
}

// unknownProgram is what a caller hears where a program can't be remembered.
func unknownProgram(err error) keyReply {
	var unclear *launch.UnclearError
	if errors.As(err, &unclear) {
		return keyReply{Error: keyUnclear, Script: unclear.Script}
	}
	return keyReply{Error: keyChanged}
}

// browser is the port of the browser to fill, and what is closed once its
// folder is gone, if cadenza made that one. fill is the port or the folder.
// What the person is told of it is what was seen here, not what the agent says.
func (h *keeper) browser(ctx context.Context, fill string) (port string, tidy <-chan struct{}) {
	var profile *keyfill.Profile
	if port = fill; filepath.IsAbs(port) {
		state, err := h.a.keyState()
		if err != nil {
			return "", nil
		}
		port, profile = keyfill.OpenProfile(state, port)
	}
	if profile != nil && !profile.InUse(ctx) {
		profile.Close()
		profile = nil
	}
	if profile == nil {
		h.plan.Keeps = !h.plan.IsPasskey()
		h.notes = append(h.notes, profileStays)
		return port, nil
	}
	h.notes = append(h.notes, profileGoes)
	gone := make(chan struct{})
	// At once and by itself: the browser may end long before the key's time.
	ctx = context.WithoutCancel(ctx)
	go func() {
		defer close(gone)
		if !profile.RemoveAfter(ctx, h.a.Sleep) {
			h.browserKept(ctx)
		}
	}()
	return port, gone
}

// browserKept tells the person what the question didn't: something of the
// browser that was filled in may still be on this computer.
func (h *keeper) browserKept(ctx context.Context) {
	if s := h.filled.Load(); s != nil {
		report := *s
		report.Reason = w.BrowserKept
		h.statement(ctx, report)
	}
}

// Whether swap keeps what it holds unreadable. Tests decide it themselves.
var swapIsSafe = memory.SwapIsSafe

const (
	unlockedSafe = "This computer doesn't lock memory for keys. Its swap is encrypted or off, so nothing readable reaches the disk."
	unlockedSwap = "This computer doesn't lock memory for keys. They may reach the disk in its swap."
	profileGoes  = "cadenza removes this browser's profile once the browser has ended, if that is within a day."
	profileStays = "cadenza doesn't remove this browser's profile, and what is filled may stay in its files. Start the browser with the folder that cadenza key browser prints, and give --fill that folder."
	// keyUnlocked refuses before anybody is asked.
	keyUnlocked = "unlocked"
	keyNoTree   = "no_tree"
)

// room takes the memory for the values before anybody is asked for one. Where
// it can't be locked, the caller hears so first, and it goes on only if the
// swap is no risk or the caller accepts it. Both are signed as they are: the
// card says something only where both are against the person.
func (h *keeper) room(accepted bool) bool {
	h.plan.Swap, h.plan.Unlocked = false, false
	if h.plan.IsPasskey() || len(h.plan.Fields) > w.MaxFields {
		return true // nothing is given, or nobody is asked
	}
	h.buffers.allocate(len(h.plan.Fields))
	locked := len(h.buffers.locked) == len(h.plan.Fields)
	h.plan.Swap, h.plan.Unlocked = !swapIsSafe(), !locked
	switch {
	case locked:
	case !h.plan.Swap:
		h.notes = append(h.notes, unlockedSafe)
	case accepted:
		h.notes = append(h.notes, unlockedSwap)
	default:
		return false
	}
	return true
}

func (h *keeper) pickup(ctx context.Context, c *net.UnixConn) string {
	r := &h.plan
	r.ID = kernel.NewID("kr")
	r.Server = h.server
	r.Machine = h.identity.Context().Machine
	r.Account = h.identity.Context().Account
	r.Helper = h.identity.ID()
	r.Agent = h.c.sess.Agent
	r.Session = h.c.sess.ID
	r.V = 2
	r.Kind = w.KindKey
	r.Suite = w.Suite
	start := h.clock.Awake()
	r.Asked = h.clock.Now().Unix()
	r.Deadline = r.Asked + 600
	if len(r.Fields) == 0 {
		return keyUnfit
	}
	otp := r.Fields[0].Kind == w.OTP
	if otp {
		r.Deadline = r.Asked + w.OTPAnswerSeconds
	}
	key := newOpening()
	defer key.wipe()
	var e error
	if r.Key, e = key.public(); e != nil {
		return w.Lost
	}
	body, e := w.EncodeRequest(*r)
	if e != nil {
		return keyUnfit
	}
	var reply spec.KeyState
	post := w.Post{Request: string(body), Sig: w.Base64(h.identity.Sign(w.PrefixRequest, body))}
	if e := h.c.call(ctx, "key-ask", nil, nil, post, &reply); e != nil {
		if reason := h.notAsked(e); reason != "" {
			return reason
		}
		h.end(ctx, r.ID, w.EndLost)
		return w.Offline
	}
	if reply.State == w.Busy && validKeyID(reply.ID) {
		r.ID = reply.ID
		return w.Busy
	}
	if reply.State != w.Waiting {
		return w.Refused
	}
	if !keyWrite(c, keyReply{ID: r.ID}) {
		h.end(ctx, r.ID, w.EndCancel)
		return w.Lost
	}
	return h.poll(ctx, c, start, key, body)
}

// notAsked is why the server took no request, "" when it may have taken it.
func (h *keeper) notAsked(e error) string {
	var refused *kernel.Error
	if !errors.As(e, &refused) {
		return ""
	}
	switch refused.Reason {
	case kernel.ReasonNotPaired, kernel.ReasonBlocked, kernel.ReasonStale, kernel.ReasonNeedsUpdate:
		return refused.Reason
	}
	if refused.Kind == kernel.KindRateLimited {
		h.wait = refused.RetryAfter
		return kernel.ReasonTooMany
	}
	return ""
}

func (h *keeper) poll(ctx context.Context, c *net.UnixConn, start time.Duration, key *opening, body []byte) string {
	r := &h.plan
	for {
		if !keyPeer(c) || !h.loggedIn() || ctx.Err() != nil {
			h.end(ctx, r.ID, w.EndCancel)
			return w.Stopped
		}
		sent := h.clock.Awake()
		if sent-start >= time.Duration(r.Deadline-r.Asked)*time.Second || sent < start {
			h.end(ctx, r.ID, w.EndDeadline)
			return w.Expired
		}
		state, ok := h.statement(ctx, w.Statement{ID: r.ID, Op: w.OpCheck})
		if !ok {
			h.end(ctx, r.ID, w.EndLost)
			return w.Lost
		}
		switch state.State {
		case w.Waiting:
			if h.a.Sleep(ctx, time.Second) != nil {
				h.end(ctx, r.ID, w.EndCancel)
				return w.Stopped
			}
			continue
		case w.Closed:
			return state.Result
		case w.Live, w.Sent:
		default:
			h.end(ctx, r.ID, w.EndLost)
			return w.Lost
		}
		return h.open(ctx, key, body, state, start, sent)
	}
}

func (h *keeper) open(ctx context.Context, key *opening, body []byte, state w.State, start, sent time.Duration) string {
	r := &h.plan
	sealed, e := w.FromBase64(state.Sealed)
	if e != nil || len(sealed) != w.SealedSize {
		h.end(ctx, r.ID, w.EndLost)
		return w.Lost
	}
	var answered int64
	h.values, answered, e = key.open(h.buffers.raw, body, sealed, state.Duration)
	key.wipe()
	clear(sealed)
	if e != nil {
		h.end(ctx, r.ID, w.EndLost)
		return w.Lost
	}
	if !h.setLimit(state, start, sent, answered) {
		h.end(ctx, r.ID, w.EndDeadline)
		return w.Expired
	}
	return ""
}

// only uses a key that is for once. The server hears of one that was given and
// not used, and doesn't hold its name for the rest of its minute.
func (h *keeper) only(ctx context.Context, c *net.UnixConn) {
	h.start(ctx, c, h.plan, true)
	if h.over != "" {
		h.putAway(ctx)
	} else if h.attempt == 0 {
		h.end(ctx, h.plan.ID, w.EndLost)
	}
}

// first uses a key for a time at once. It reports whether it is over with that.
func (h *keeper) first(ctx context.Context, c *net.UnixConn) bool {
	end := h.start(ctx, c, h.plan, true)
	if end {
		h.putAway(ctx)
	}
	return end
}

// putAway tells the server that a key is gone before its time, for the page or
// the program it was for is. Its name would stay taken otherwise.
func (h *keeper) putAway(ctx context.Context) {
	if h.over != "" {
		h.end(ctx, h.plan.ID, h.over)
	}
}

type keyCall struct {
	c *net.UnixConn
	r w.Request
}

func (h *keeper) runContext(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	return ctx, func() { cancel(h.why) }
}

func (h *keeper) checkDue(elapsed time.Duration) bool {
	return elapsed >= 2*time.Second
}

func (h *keeper) serve(ctx context.Context, l *net.UnixListener) {
	ctx, cancel := h.runContext(ctx)
	defer cancel()
	h.why = w.Stopped
	calls := make(chan keyCall)
	go acceptKeys(ctx, l, calls)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	last := h.clock.Awake()
	for {
		select {
		case <-ctx.Done():
			return
		case call, ok := <-calls:
			if !ok {
				return
			}
			end := h.start(ctx, call.c, call.r, false)
			_ = call.c.Close()
			if end {
				h.putAway(ctx)
				return
			}
		case <-tick.C:
			now := h.clock.Awake()
			if now >= h.deadline || now < last {
				h.why = w.Expired
				h.end(ctx, h.plan.ID, w.EndDeadline)
				return
			}
			if !h.loggedIn() {
				h.end(ctx, h.plan.ID, w.EndLogout)
				return
			}
			if h.checkDue(now - last) {
				last = now
				if !h.live(ctx) {
					return
				}
			}
		}
	}
}

// live asks the server whether the key may still be used. No answer changes
// nothing.
func (h *keeper) live(ctx context.Context) bool {
	state, ok := h.inUse(ctx, h.plan.ID)
	if !ok || state.State == w.Live {
		return true
	}
	if state.Result == w.Over {
		h.why = w.Expired
	}
	return false
}

func acceptKeys(ctx context.Context, l *net.UnixListener, calls chan<- keyCall) {
	slots := make(chan struct{}, 16)
	for {
		c, e := l.AcceptUnix()
		if e != nil {
			return
		}
		select {
		case slots <- struct{}{}:
		default:
			_ = c.Close()
			continue
		}
		go func() {
			defer func() { <-slots }()
			_ = c.SetDeadline(time.Now().Add(2 * time.Second))
			var r w.Request
			if keyRead(c, &r) && keyPeer(c) {
				select {
				case calls <- keyCall{c, r}:
					return
				case <-ctx.Done():
				}
			}
			_ = c.Close()
		}()
	}
}
