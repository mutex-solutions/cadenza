package harness

import (
	"context"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Per-address limits of the calls that need no login (internal/adapters/httpapi).
const (
	pairStartsPerAddr = 10
	pairPollsPerAddr  = 120
	loginsPerAddr     = 5
	// loginSamples: a login hashes the password on purpose (about 0.1 s),
	// so fewer samples keep the quick tier quick.
	loginSamples = 40
	// pairSamples: each pairing sample uses up part of a loopback address's
	// per-minute allowance; pairing a machine is rare anyway.
	pairSamples = 200
)

func accessActions() []Action {
	return []Action{
		// Profile warms one session. Rotating machines here would measure more first mints in larger libraries.
		{Name: "session-key", Endpoint: "session-key", Rate: 0.1, Call: func(w *World, _ int) Call {
			return sessionKeyCall(w.machines[0], "bench-key-probe")
		}, Background: func(w *World, i int) Call {
			return sessionKeyCall(w.machines[i%len(w.machines)], "bench-key-load")
		}},
		{Name: "session-end", Endpoint: "session-end", Setup: sessionsToEnd, Call: func(w *World, i int) Call {
			return Call{Method: "DELETE", Path: "/api/v1/session", Token: w.queue[i]}
		}},
		{Name: "session-revoke", Endpoint: "session-revoke", Setup: newSessions, Call: func(w *World, i int) Call {
			return Call{Method: "DELETE", Path: "/api/v1/sessions/" + w.queue[i], Token: w.owner}
		}},
		{Name: "machine-rename", Endpoint: "machine-rename", Setup: machineIDs, Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/machines/" + w.queue[i%len(w.queue)] + "/rename", Token: w.owner,
				Body: spec.RenameMachineInput{Name: fmt.Sprintf("renamed-%d", w.seq.Add(1))}}
		}},
		{Name: "pair-start", Endpoint: "pair-start", Rotates: true, MaxSamples: pairSamples, Call: func(w *World, _ int) Call {
			return Call{Method: "POST", Path: "/api/v1/pair", From: w.from("pair-start", pairStartsPerAddr),
				Body: spec.PairStartInput{Hostname: "new-vm"}}
		}},
		{Name: "pair-approve", Endpoint: "pair-approve", Rotates: true, MaxSamples: pairSamples, Setup: startPairings, Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/pair/approve", Token: w.owner,
				Body: spec.PairApproveInput{Code: w.pairs[i].Code, Name: fmt.Sprintf("paired-%s-%d", w.run, i)}}
		}},
		{Name: "pair-poll", Endpoint: "pair-poll", Rotates: true, MaxSamples: pairSamples, Setup: startPairings, Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/pair/" + w.pairs[i].PairID + "/poll", From: w.from("pair-poll", pairPollsPerAddr),
				Body: spec.PairPollInput{Secret: w.pairs[i].Secret}}
		}},
		{Name: "login", Endpoint: "login", Rotates: true, MaxSamples: loginSamples, Call: func(w *World, _ int) Call {
			return Call{Method: "POST", Path: "/api/v1/auth/login", From: w.from("login", loginsPerAddr),
				Body: spec.LoginInput{Password: dataset.Password}}
		}},
	}
}

func sessionKeyCall(machine, external string) Call {
	return Call{Method: "POST", Path: "/api/v1/sessions", Token: machine,
		Body: spec.SessionKeyInput{Agent: "codex", AgentSessionID: external}}
}

// from is the next source address for a rate-limited endpoint. When the pool
// is exhausted it returns the default address and the call is refused, which
// the report shows as errors.
func (w *World) from(endpoint string, perAddr int) string {
	addr, err := w.addrs.next(endpoint, perAddr)
	if err != nil {
		return ""
	}
	return addr
}

// newSessions starts n agent sessions on the first machine for revoking.
func newSessions(ctx context.Context, w *World, n int) error {
	return queueSessions(ctx, w, n, false)
}

func sessionsToEnd(ctx context.Context, w *World, n int) error {
	return queueSessions(ctx, w, n, true)
}

func queueSessions(ctx context.Context, w *World, n int, byKey bool) error {
	w.queue = w.queue[:0]
	round := w.seq.Add(1)
	for i := range n {
		var out spec.SessionKeyOutput
		call := Call{Method: "POST", Path: "/api/v1/sessions", Token: w.machines[0],
			Body: spec.SessionKeyInput{Agent: "gemini", AgentSessionID: fmt.Sprintf("bench-revoke-%s-%d-%d", w.run, round, i)}}
		if _, err := w.c.Do(ctx, call, &out); err != nil {
			return err
		}
		if byKey {
			w.queue = append(w.queue, out.SessionKey)
		} else {
			w.queue = append(w.queue, out.SessionID)
		}
	}
	return nil
}

func machineIDs(ctx context.Context, w *World, _ int) error {
	var out spec.MachineList
	if _, err := w.c.Do(ctx, Call{Method: "GET", Path: "/api/v1/machines", Token: w.owner}, &out); err != nil {
		return err
	}
	w.queue = w.queue[:0]
	for _, m := range out.Machines {
		w.queue = append(w.queue, m.ID)
	}
	if len(w.queue) == 0 {
		return fmt.Errorf("no machines to rename")
	}
	return nil
}

// startPairings starts n pairings, as n new machines running `cadenza login`.
func startPairings(ctx context.Context, w *World, n int) error {
	w.pairs = w.pairs[:0]
	for range n {
		var out spec.PairStartOutput
		call := Call{Method: "POST", Path: "/api/v1/pair", From: w.from("pair-start", pairStartsPerAddr), Body: spec.PairStartInput{Hostname: "new-vm"}}
		if _, err := w.c.Do(ctx, call, &out); err != nil {
			return err
		}
		w.pairs = append(w.pairs, out)
	}
	return nil
}
