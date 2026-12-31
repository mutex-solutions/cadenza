//go:build linux || darwin

package cli

import (
	"bytes"
	"context"
	"net"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/keyfill"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func (h *keeper) contains(text string) bool {
	for _, v := range h.values {
		if bytes.Contains([]byte(text), v) {
			return true
		}
	}
	return false
}

func (h *keeper) command(r w.Request, auto bool) (w.Statement, bool) {
	p := h.plan
	s := w.Statement{ID: p.ID, Op: w.OpStart, Kind: w.Run, Method: p.Method, Attempt: h.attempt + 1}
	if p.Name != r.Name {
		return s, false
	}
	if auto {
		s.Kind = w.Automatic
		if !sameKeyPlan(p, r) {
			return s, false
		}
	} else if h.once {
		return s, false
	}
	if p.Method == w.Fill {
		return s, auto || emptyFillRun(r)
	}
	if len(r.Argv) == 0 || r.Program == "" || r.Folder == "" {
		return s, false
	}
	if !auto && slices.ContainsFunc(h.values, func(v []byte) bool { return len(v) < 8 }) {
		return s, true
	}
	if !auto && h.includesValue(r) {
		return s, false
	}
	s.Argv = r.Argv
	s.Program = r.Program
	s.Folder = r.Folder
	return s, true
}

// Starts are serialized, but the programs may run together.
// Only the private connection can ask for an automatic launch.
func (h *keeper) start(ctx context.Context, c *net.UnixConn, r w.Request, auto bool) bool {
	_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	limit := h.deadline
	if auto {
		limit = h.automatic
	}
	fail := func(reason string) bool { keyWrite(c, keyReply{Error: reason, Wait: h.wait}); return h.once }
	s, ok := h.command(r, auto)
	if !ok {
		return fail(w.Refused)
	}
	ready := func() bool { return keyPeer(c) && h.loggedIn() && h.clock.Awake() < limit }
	if !ready() {
		return fail(w.Expired)
	}
	start := keyStart{plan: r, statement: s, limit: limit}
	if !auto && h.page == nil { // the first command's caller started this helper: both live in one place
		if start.room, ok = h.tree.Room(c); !ok {
			if h.tree.Gone() {
				h.over, h.why = w.EndLost, w.Lost
				fail(keyGone)
				return true
			}
			return fail(keySandbox)
		}
	}
	if auto && h.page == nil {
		if start.files = h.files; !start.files.Same() {
			h.over = w.EndCancel
			fail(keyChanged)
			return true
		}
	}
	return h.authorize(ctx, c, start, ready, fail)
}

type keyStart struct {
	plan      w.Request
	statement w.Statement
	limit     time.Duration
	room      *launch.Room // what the command takes from its caller
	files     launch.Files // of the command the person saw
}

func (h *keeper) authorize(ctx context.Context, c *net.UnixConn, start keyStart, ready func() bool, fail func(string) bool) bool {
	s := start.statement
	h.attempt = s.Attempt
	said := h.say(ctx, s)
	if said.wait > 0 { // the server never saw this start
		h.attempt--
		h.wait = said.wait
		return fail(kernel.ReasonTooMany)
	}
	if said.reason != "" { // it refused this start, and knows why
		h.attempt--
		return fail(said.reason)
	}
	state, valid := said.state, said.ok
	notRun := func(reason string) {
		report := w.Statement{ID: s.ID, Op: w.OpReport, Attempt: s.Attempt, Result: w.DidNotRun}
		if h.page != nil {
			report.Method = w.Fill
			report.Reason = reason
		}
		h.tell(context.WithoutCancel(ctx), report)
	}
	if !valid || !state.Authorized || state.Attempt != s.Attempt {
		if valid && state.State == w.Closed {
			fail(state.Result)
			return true
		}
		notRun(w.Lost)
		return fail(w.Offline)
	}
	h.started++
	if !ready() {
		notRun(w.Expired)
		return fail(w.Expired)
	}
	if h.page != nil {
		// Recheck the pinned document after authorization so even a proven
		// zero-write failure has a numbered receipt.
		result := h.page.Prepare(s.Kind == w.Run)
		if result.Checked {
			result = h.page.Fill(h.values, ready)
		}
		return h.fillResult(ctx, c, result, s.Attempt)
	}
	// A short value leaves the command out of the receipt, not out of the launch.
	s.Argv, s.Program, s.Folder = start.plan.Argv, start.plan.Program, start.plan.Folder
	start.statement = s
	if !h.execute(ctx, c, start) {
		notRun(w.Lost)
	}
	return h.once
}

func (h *keeper) fillResult(ctx context.Context, c *net.UnixConn, r keyfill.Result, attempt int64) bool {
	if r.Unknown {
		h.over = w.EndLost
		keyWrite(c, keyReply{Error: w.Lost})
		return true
	}
	// Words of a fixed list and numbers, to the server and to the agent: the
	// page has the key by now, and could put it into anything of its own.
	s := w.Statement{ID: h.plan.ID, Op: w.OpReport, Attempt: attempt, Method: w.Fill, Reason: r.Reason, Result: w.DidNotRun}
	if r.Filled {
		s.Result = w.Worked
		s.Submitted = r.Submitted
	} else if r.Wrote > 0 {
		s.Result = w.Failed
		s.Status = 1
	}
	if h.once {
		h.buffers.wipe() // before anything waits for the server
	}
	h.tell(ctx, s)
	if s.Result != w.DidNotRun {
		h.filled.Store(&s)
	}
	keyWrite(c, keyReply{ID: h.plan.ID, Error: r.Reason, Fits: r.Fits, Filled: r.Filled, Pressed: r.Pressed, Submitted: r.Submitted, Until: h.until})
	if r.Reason == w.PageChanged {
		h.over = w.EndCancel
	}
	return h.once || h.over != ""
}

func sameKeyPlan(a, b w.Request) bool {
	return a.Method == b.Method && a.Program == b.Program && a.Folder == b.Folder &&
		slices.Equal(a.Argv, b.Argv) && slices.Equal(a.Vars, b.Vars) && a.Site == b.Site && a.Submit == b.Submit && slices.Equal(a.Fields, b.Fields)
}

func emptyFillRun(r w.Request) bool {
	return r.Program == "" && r.Folder == "" && len(r.Argv) == 0 && r.Site == "" && len(r.Fields) == 0 && r.Submit == "" && r.Method == ""
}

func (h *keeper) includesValue(r w.Request) bool {
	return h.contains(r.Program) || h.contains(r.Folder) || slices.ContainsFunc(r.Argv, h.contains)
}
