package storetest

import (
	"fmt"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// raceCalls is how many requests run at once in the race tests.
const raceCalls = 40

// The permission transaction locks the actual artifact for each request.
func requestTarget(t *testing.T, s Store, id string) {
	t.Helper()
	th, err := library.NewOwnerArtifact(owner, librarydomain.KindCanvas, "Plan", t0)
	must(t, err)
	th.ID = id
	must(t, s.Library().CreateThread(ctx, th))
}

// Requests made at the same moment still respect the 20-per-machine limit,
// and the same session asking for the same artifact at once ends with one
// request and no errors. On Postgres these really run in parallel; on
// SQLite they serialize on its one writer.
func testRequestRace(t *testing.T, s Store) {
	svc := permission.NewService(permission.Deps{Store: s.Permission(), Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0)})
	canvas := func(i int) permissiondomain.Artifact {
		return permissiondomain.Artifact{ID: fmt.Sprintf("t_race_%d", i), Owner: owner, Author: permissiondomain.AuthorOwner}
	}
	for i := range raceCalls {
		requestTarget(t, s, canvas(i).ID)
		liveSession(t, s, "m_race", fmt.Sprintf("s_race_%d", i))
	}
	liveSession(t, s, "m_same", "s_same")
	errs := make([]error, raceCalls)
	ids := make([]string, raceCalls)
	parallel(func(i int) {
		v := permissiondomain.Viewer{Owner: owner, MachineID: "m_race", SessionID: fmt.Sprintf("s_race_%d", i)}
		_, errs[i] = svc.Request(ctx, v, canvas(i), "", false)
	})
	allowed := 0
	for i, err := range errs {
		switch {
		case err == nil:
			allowed++
		case !kernel.Is(err, kernel.KindForbidden):
			t.Fatalf("request %d: %v (only the limit may refuse)", i, err)
		}
	}
	if allowed != permission.MaxOpenPerMachine {
		t.Fatalf("%d requests open on one machine, the limit is %d", allowed, permission.MaxOpenPerMachine)
	}
	one := permissiondomain.Viewer{Owner: owner, MachineID: "m_same", SessionID: "s_same"}
	parallel(func(i int) {
		out, err := svc.Request(ctx, one, canvas(0), "", false)
		ids[i], errs[i] = out.RequestID, err
	})
	for i := range ids {
		if errs[i] != nil || ids[i] != ids[0] || ids[0] == "" {
			t.Fatalf("call %d: %q %v, want one merged request %q", i, ids[i], errs[i], ids[0])
		}
	}
	if rows, _ := s.Permission().ListOpenRequests(ctx, owner, t0); len(rows) != permission.MaxOpenPerMachine+1 {
		t.Fatalf("%d open requests stored", len(rows))
	}
}

// parallel runs fn(0) … fn(raceCalls-1) at once and waits for them.
func parallel(fn func(i int)) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range raceCalls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			fn(i)
		}()
	}
	close(start)
	wg.Wait()
}

// liveSession stores a live agent session with this id on machineID, and
// the machine if it isn't stored yet.
func liveSession(t *testing.T, s Store, machineID, id string) {
	t.Helper()
	a := s.Access()
	if _, err := a.GetMachine(ctx, owner, machineID); kernel.Is(err, kernel.KindNotFound) {
		must(t, a.CreateMachine(ctx, &accessdomain.Machine{ID: machineID, Owner: owner, Name: "vm", KeyHash: kernel.NewID("k"),
			CreatedAt: t0, LastSeenAt: t0}))
	}
	must(t, a.CreateAgentSession(ctx, &accessdomain.AgentSession{ID: id, Owner: owner, MachineID: machineID, Agent: "claude-code",
		ExternalID: id, KeyHash: kernel.NewID("k"), CreatedAt: t0, LastUsedAt: t0}))
}
