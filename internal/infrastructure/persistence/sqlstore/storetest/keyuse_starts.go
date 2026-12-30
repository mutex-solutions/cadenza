package storetest

import (
	"reflect"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

func keyOnce(w *keyWorld) {
	id := onceAnswered(w.allowed())
	onceFetched(w, id)
	onceUsed(w, id)
	other, err := w.svc.Request(w.ctx, keyuse.Person{Owner: owner, SignIn: "d_other"}, id)
	if err != nil || other.Mine {
		w.Errorf("for another sign-in: mine %t, %v", other.Mine, err)
	}
	w.ask(once) // the name is free again, and nobody waits after a key
}

// bare is a row without what was signed, to compare the rest at once.
func bare(r keyuse.RequestRow) keyuse.RequestRow {
	r.Request, r.Sig, r.Runs, r.Counts = "", "", nil, keyuse.RunCounts{}
	return r
}

func onceAnswered(w *keyWorld) string {
	id, request, sig := w.aRequest(once)
	_, err := w.svc.Ask(w.ctx, w.agent, request, sig)
	must(w.T, err)
	got := w.stands(id, "waiting", "")
	if got.Request != request || got.Sig != sig {
		w.Error("the owner doesn't read what the computer signed")
	}
	want := keyuse.RequestRow{ID: id, Machine: w.agent.MachineID, Name: "vm", HelperID: helperName(w.helper), User: "lan", State: "waiting", Asked: t0}
	if got = bare(got); !reflect.DeepEqual(got, want) {
		w.Errorf("a waiting request: %+v, want %+v", got, want)
	}
	if got, err := w.check(id); err != nil || got != (keywire.State{State: "waiting", ID: id}) {
		w.Errorf("check while waiting: %+v, %v", got, err)
	}
	_, err = w.answer(id, keywire.QuarterHour)
	w.refused("a time for one use", err, kernel.KindInvalid, "")
	if got, err := w.answer(id, 0); err != nil || got.State != "sent" {
		w.Fatalf("answer: %+v, %v", got, err)
	}
	want.State, want.Mine, want.Given = "sent", true, t0
	if got := bare(w.stands(id, "sent", "")); !reflect.DeepEqual(got, want) {
		w.Errorf("a sent request: %+v, want %+v", got, want)
	}
	_, err = w.answer(id, 0)
	w.refused("a second answer", err, kernel.KindConflict, kernel.ReasonJustAnswered)
	return id
}

func onceFetched(w *keyWorld, id string) {
	if got, err := w.check(id); err != nil || got != (keywire.State{State: "live", Sealed: w.sealed, Remaining: 60, ID: id}) {
		w.Errorf("the check that fetches the key: %s with %d letters, %d s, %v", got.State, len(got.Sealed), got.Remaining, err)
	}
	w.sealedOnlyInSent(id)
	if got, err := w.check(id); err != nil || got.State != "live" || got.Sealed != "" {
		w.Errorf("the next check: %s with %d letters, %v; the key goes out once", got.State, len(got.Sealed), err)
	}
}

func onceUsed(w *keyWorld, id string) {
	if got := w.started(id, aStart(keywire.Automatic, 1)); got.State != "closed" || got.Result != "consumed" {
		w.Errorf("the start: %+v", got)
	}
	want := keydomain.Run{Owner: owner, RequestID: id, Attempt: 1, Kind: keywire.Automatic, Argv: []string{"tool", ""}, Program: "/bin/tool", Folder: "/work",
		AuthorizedAt: t0, Result: "unknown"}
	stands := func(what string, counts keyuse.RunCounts) {
		w.Helper()
		got := w.stands(id, "closed", "consumed")
		if got.Counts != counts || !reflect.DeepEqual(got.Runs, []keydomain.Run{want}) {
			w.Errorf("%s: %+v %+v, want %+v %+v", what, got.Counts, got.Runs, counts, want)
		}
	}
	stands("before a report", keyuse.RunCounts{Unknown: 1})
	must(w.T, w.report(id, 1, keywire.Failed, 3))
	want.ReportedAt, want.Launched, want.Result, want.Code = t0, true, "failed", 3
	stands("after the report", keyuse.RunCounts{Confirmed: 1})
}

func keyForATime(w *keyWorld) {
	w.allowed()
	id := w.ask(func(r *keywire.Request) { r.Duration = keywire.Hour })
	_, err := w.answer(id, keywire.Hour)
	must(w.T, err)
	w.pass(10 * time.Second)
	got, err := w.check(id)
	if want := (keywire.State{State: "live", ID: id, Sealed: w.sealed, Duration: keywire.Hour, Until: t0.Add(time.Hour).Unix(), Remaining: 3590}); err != nil || got != want {
		w.Errorf("fetched: %s for %d, until %d, %d s left, %v", got.State, got.Duration, got.Until, got.Remaining, err)
	}
	w.started(id, aStart(keywire.Run, 1)) // may go before the approved one
	w.started(id, aStart(keywire.Automatic, 2))
	_, err = w.start(id, aStart(keywire.Automatic, 3))
	w.refused("the approved start twice", err, kernel.KindConflict, "")
	_, err = w.start(id, aStart(keywire.Run, 2))
	w.refused("a number seen before", err, kernel.KindConflict, "")
	unnamed := aStart(keywire.Run, 7)
	unnamed.Argv, unnamed.Program, unnamed.Folder = nil, "", ""
	w.started(id, unnamed)
	w.pass(3589*time.Second + 999*time.Millisecond)
	w.started(id, aStart(keywire.Run, 8))
	w.pass(time.Millisecond)
	if got, err := w.start(id, aStart(keywire.Run, 9)); err != nil || got.Authorized || got.State != "closed" || got.Result != "over" {
		w.Errorf("a start when the time is up: %+v, %v", got, err)
	}
	row := w.stands(id, "closed", "over")
	if !row.Closed.Equal(t0.Add(time.Hour)) || row.Counts.Unknown != 4 || len(row.Runs) != 4 {
		w.Fatalf("the receipt: closed %s, %+v, %d starts", row.Closed, row.Counts, len(row.Runs))
	}
	if r := row.Runs[2]; r.Attempt != 7 || len(r.Argv) != 0 || r.Program+r.Folder != "" {
		w.Errorf("a command that wasn't named: %+v", r)
	}
}

func keyOnceRefuses(w *keyWorld) {
	id := w.allowed().at(keydomain.RequestLive, 0)
	same := aStart(keywire.Automatic, 1)
	same.Kind = keywire.Run
	_, err := w.start(id, same)
	w.refused("run, with the very same command", err, kernel.KindForbidden, "")
	other := aStart(keywire.Automatic, 1)
	other.Argv = []string{"tool", "", ""}
	_, err = w.start(id, other)
	w.refused("another command", err, kernel.KindForbidden, "")
	if got := w.stands(id, "live", ""); len(got.Runs) != 0 || got.Counts != (keyuse.RunCounts{}) {
		w.Errorf("a refused start was kept: %+v", got)
	}
	w.started(id, aStart(keywire.Automatic, 1))
	if got, err := w.start(id, same); err != nil || got.Authorized || got.Result != "consumed" {
		w.Errorf("run after the one use: %+v, %v", got, err)
	}
	asked := w.ask(nil) // for a time, answered with once
	_, err = w.answer(asked, 0)
	must(w.T, err)
	_, err = w.check(asked)
	must(w.T, err)
	_, err = w.start(asked, aStart(keywire.Run, 1))
	w.refused("run, where the owner chose once", err, kernel.KindForbidden, "")
	w.pass(time.Minute)
	if got, err := w.start(asked, aStart(keywire.Automatic, 1)); err != nil || got.Authorized || got.Result != "expired" {
		w.Errorf("a start a minute later: %+v, %v", got, err)
	}
}

func keyStartsNeedLive(w *keyWorld) {
	w.allowed()
	for state, want := range map[keydomain.RequestState]string{keydomain.RequestWaiting: "waiting", keydomain.RequestSent: "sent"} {
		id := w.at(state, keywire.Hour)
		if got, err := w.start(id, aStart(keywire.Automatic, 1)); err != nil || got.Authorized || got.State != want || got.Sealed != "" {
			w.Errorf("a start while %s: %+v, %v", state, got, err)
		}
		_, err := w.svc.Stop(w.ctx, owner, id)
		must(w.T, err)
		if got := w.stands(id, "closed", map[string]string{"waiting": "refused", "sent": "stopped"}[want]); len(got.Runs) != 0 {
			w.Errorf("%d starts", len(got.Runs))
		}
		w.pass(time.Hour)
	}
}

// Reports count after the end too. They reopen nothing, and the history isn't
// kept longer for them.
func keyReports(w *keyWorld) {
	id := w.allowed().at(keydomain.RequestLive, keywire.Hour)
	for n := range int64(4) {
		w.started(id, aStart(keywire.Run, n+1))
	}
	_, err := w.start(id, aStart(keywire.Run, 4))
	w.refused("the same start again", err, kernel.KindConflict, "")
	must(w.T, w.report(id, 1, keywire.Running, 0))
	must(w.T, w.report(id, 2, keywire.Running, 0))
	must(w.T, w.report(id, 3, keywire.DidNotRun, 0))
	_, err = w.svc.Stop(w.ctx, owner, id)
	must(w.T, err)
	closed := w.stands(id, "closed", "stopped").Closed
	results := func(want string, counts keyuse.RunCounts) {
		w.Helper()
		row := w.stands(id, "closed", "stopped")
		var got []string
		for _, r := range row.Runs {
			got = append(got, r.Result)
		}
		if strings.Join(got, " ") != want || row.Counts != counts || !row.Closed.Equal(closed) {
			w.Errorf("%v %+v closed %s, want %s %+v", got, row.Counts, row.Closed, want, counts)
		}
	}
	results("running running did_not_run unknown", keyuse.RunCounts{Confirmed: 2, Unknown: 1, DidNotRun: 1})
	w.pass(60 * time.Second)
	must(w.T, w.report(id, 1, keywire.Running, 0)) // still, after the stop
	w.pass(30 * time.Second)
	results("running unknown did_not_run unknown", keyuse.RunCounts{Confirmed: 2, Unknown: 1, DidNotRun: 1})
	w.pass(20 * 24 * time.Hour)
	must(w.T, w.report(id, 2, keywire.Worked, 0))
	must(w.T, w.report(id, 2, keywire.Failed, 1)) // the first end stays
	must(w.T, w.report(id, 1, keywire.DidNotRun, 0))
	results("unknown worked did_not_run unknown", keyuse.RunCounts{Confirmed: 2, Unknown: 1, DidNotRun: 1})
	w.refused("a start nobody allowed", w.report(id, 5, keywire.Worked, 0), kernel.KindNotFound, "")
	w.refused("a report about a page", w.reported(id, keywire.Statement{Attempt: 4, Method: keywire.Fill, Result: keywire.Worked}), kernel.KindInvalid, "")
	if _, err := w.block(); err != nil {
		w.Fatal(err)
	}
	must(w.T, w.report(id, 4, keywire.Worked, 0)) // a blocked computer still says what happened
	results("unknown worked did_not_run worked", keyuse.RunCounts{Confirmed: 3, DidNotRun: 1})
	w.pass(10*24*time.Hour - 90*time.Second + time.Millisecond)
	w.purge(1)
	w.refused("a report after the history went", w.report(id, 4, keywire.Worked, 0), kernel.KindForbidden, kernel.ReasonBadSignature)
}

func keyReportsAfterRemoval(w *keyWorld) {
	id := w.allowed().at(keydomain.RequestLive, keywire.Hour)
	w.started(id, aStart(keywire.Run, 1))
	must(w.T, w.report(id, 1, keywire.Running, 0))
	before := w.helper
	w.remove()
	w.refused("a report of a removed computer", w.report(id, 1, keywire.Worked, 0), kernel.KindConflict, kernel.ReasonNotPaired)
	w.fresh()
	w.allowed()
	w.helper = before
	w.refused("one after another identity paired", w.report(id, 1, keywire.Worked, 0), kernel.KindConflict, kernel.ReasonNotPaired)
	if got := w.stands(id, "closed", "stopped"); got.Counts.Confirmed != 1 {
		w.Errorf("a removal changed the counts: %+v", got.Counts)
	}
	if r, err := w.store.Keys().KeyRun(w.ctx, owner, id, 1); err != nil || r.Result != "running" {
		w.Errorf("the refused report was stored: %+v, %v", r, err)
	}
}

// The first hundred starts are listed, all are counted, and a command nobody
// lists isn't stored again and again.
func keyStartLimit(w *keyWorld) {
	id := w.allowed().at(keydomain.RequestLive, keywire.Hour)
	for i := range int64(1000) {
		w.started(id, aStart(keywire.Run, 2*i+1))
	}
	if got, err := w.start(id, aStart(keywire.Run, 2001)); err == nil && got.Authorized {
		w.Fatal("one more start allowed")
	}
}

func keyManyStarts(w *keyWorld) {
	id := w.allowed().at(keydomain.RequestLive, keywire.Hour)
	for n := range int64(103) {
		w.started(id, aStart(keywire.Run, 2*n+1)) // with gaps
	}
	must(w.T, w.report(id, 1, keywire.Running, 0))
	for _, n := range []int64{199, 201, 203} { // the hundredth and the two after it
		must(w.T, w.report(id, n, keywire.Running, 0))
	}
	w.pass(time.Minute)
	for _, n := range []int64{199, 201} {
		must(w.T, w.report(id, n, keywire.Running, 0))
	}
	must(w.T, w.report(id, 203, keywire.Worked, 0))
	must(w.T, w.report(id, 205, keywire.DidNotRun, 0))
	row := w.stands(id, "live", "")
	want := keyuse.RunCounts{Confirmed: 4, DidNotRun: 1, Unknown: 98}
	if len(row.Runs) != 100 || row.Counts != want || row.Runs[99].Attempt != 199 {
		w.Fatalf("%d listed, %+v", len(row.Runs), row.Counts)
	}
	list, err := w.svc.Requests(w.ctx, w.person)
	if err != nil || len(list) != 1 || len(list[0].Runs) != 100 || list[0].Counts != row.Counts {
		w.Errorf("the list differs from the request: %v", err)
	}
	for n, want := range map[int64]time.Time{199: t0.Add(time.Minute), 201: t0, 203: t0.Add(time.Minute)} {
		r, err := w.store.Keys().KeyRun(w.ctx, owner, id, n)
		if err != nil || !r.ReportedAt.Equal(want) || (len(r.Argv) == 0) != (n > 199) {
			w.Errorf("start %d: heard of at %s, %d arguments, %v", n, r.ReportedAt, len(r.Argv), err)
		}
	}
}

// A long command is kept as its start, and says so. The list has no commands,
// and a request with a hundred long ones shows the newest whole.
func keyLongCommands(w *keyWorld) {
	id := w.allowed().at(keydomain.RequestLive, keywire.Hour)
	long := aStart(keywire.Run, 0)
	long.Argv, long.Program = []string{"tool", strings.Repeat("&", 7<<10)}, "/"+strings.Repeat("&", 7<<10)
	for n := range int64(keydomain.MaxKept) {
		long.Attempt = n + 1
		w.started(id, long)
	}
	kept, err := w.store.Keys().KeyRun(w.ctx, owner, id, 1)
	if err != nil || !kept.Cut || kept.Text() > keywire.MaxCommand || len(kept.Argv) != 2 || !strings.HasPrefix(long.Argv[1], kept.Argv[1]) {
		w.Errorf("of a long command %d bytes are kept, cut %t, %v", kept.Text(), kept.Cut, err)
	}
	row, all := w.stands(id, "live", ""), 0
	for _, r := range row.Runs {
		all += r.Text()
	}
	if last := row.Runs[99]; all > 160<<10 || last.Text() != kept.Text() || !row.Runs[0].Cut || row.Runs[0].Argv[0] != "tool" {
		w.Errorf("the request shows %d bytes of commands, %d of the newest and %d of the oldest", all, last.Text(), row.Runs[0].Text())
	}
	list, err := w.svc.Requests(w.ctx, w.person)
	must(w.T, err)
	for _, r := range list[0].Runs {
		if r.Text() != 0 || r.Result != keywire.Unknown {
			w.Fatalf("a start in the list: %+v", r)
		}
	}
}

// A filled page is counted as a use as soon as anything was written.
func keyFillEnds(w *keyWorld) {
	w.allowed()
	fill := keywire.Statement{Op: keywire.OpStart, Kind: keywire.Automatic, Method: keywire.Fill, Attempt: 1}
	for what, x := range map[string]struct {
		says   *keywire.Statement
		counts keyuse.RunCounts
	}{
		"filled":         {&keywire.Statement{Result: keywire.Worked}, keyuse.RunCounts{Confirmed: 1}},
		"in part":        {&keywire.Statement{Result: keywire.Failed, Status: 1, Reason: keywire.PageChanged}, keyuse.RunCounts{Confirmed: 1}},
		"another site":   {&keywire.Statement{Result: keywire.DidNotRun, Reason: keywire.WrongSite, Page: "https://studlo.test"}, keyuse.RunCounts{DidNotRun: 1}},
		"no such field":  {&keywire.Statement{Result: keywire.DidNotRun, Reason: keywire.FieldMissing}, keyuse.RunCounts{DidNotRun: 1}},
		"nobody says so": {nil, keyuse.RunCounts{Unknown: 1}},
	} {
		id := w.ask(func(r *keywire.Request) { aPage(r); once(r) })
		_, err := w.answer(id, 0)
		must(w.T, err)
		_, err = w.check(id)
		must(w.T, err)
		_, err = w.start(id, aStart(keywire.Automatic, 1))
		w.refused("a command for a page", err, kernel.KindForbidden, "")
		again := fill
		again.Kind = keywire.Run
		_, err = w.start(id, again)
		w.refused("a second fill for one use", err, kernel.KindForbidden, "")
		if got := w.started(id, fill); got.Result != "consumed" {
			w.Errorf("%s: %+v", what, got)
		}
		w.refused("a report about a command", w.report(id, 1, keywire.Worked, 0), kernel.KindInvalid, "")
		if x.says != nil {
			x.says.Attempt, x.says.Method = 1, keywire.Fill
			must(w.T, w.reported(id, *x.says))
		}
		got := w.stands(id, "closed", "consumed")
		if got.Counts != x.counts || len(got.Runs) != 1 || x.says != nil && (got.Runs[0].Result != x.says.Result || got.Runs[0].Reason != x.says.Reason) {
			w.Errorf("%s: %+v %+v", what, got.Counts, got.Runs)
		}
	}
	id := w.ask(aPage) // for a time: the same plan again
	_, err := w.answer(id, keywire.QuarterHour)
	must(w.T, err)
	_, err = w.check(id)
	must(w.T, err)
	w.started(id, fill)
	again := fill
	again.Kind, again.Attempt = keywire.Run, 2
	w.started(id, again)
}

// A code: two minutes to answer it, and fifteen seconds from then to its use.
func keyCodes(w *keyWorld) {
	w.allowed()
	poll := func(id string, d time.Duration) {
		w.Helper()
		for ; d > 0; d -= 20 * time.Second {
			w.pass(min(d, 20*time.Second))
			_, err := w.check(id)
			must(w.T, err)
		}
	}
	id := w.ask(aCode)
	poll(id, 119*time.Second)
	_, err := w.answer(id, 0)
	must(w.T, err)
	w.pass(5 * time.Second)
	if got, err := w.check(id); err != nil || got.Sealed == "" || got.Remaining != 10 || got.Until != t0.Add(134*time.Second).Unix() {
		w.Errorf("a code after 5 s: %s, %d s left, %v", got.State, got.Remaining, err)
	}
	w.pass(10*time.Second - time.Millisecond)
	w.started(id, aStart(keywire.Automatic, 1))

	id = w.ask(aCode)
	_, err = w.answer(id, 0)
	must(w.T, err)
	_, err = w.check(id)
	must(w.T, err)
	w.pass(15 * time.Second)
	if got, err := w.start(id, aStart(keywire.Automatic, 1)); err != nil || got.Authorized || got.Result != "expired" {
		w.Errorf("a code after 15 s: %+v, %v", got, err)
	}

	id = w.ask(aCode)
	_, err = w.answer(id, 0)
	must(w.T, err)
	w.pass(15 * time.Second)
	if got, err := w.check(id); err != nil || got.Sealed != "" || got.Result != "expired" {
		w.Errorf("a code nobody fetched for 15 s: %s with %d letters, %v", got.State, len(got.Sealed), err)
	}

	id = w.ask(aCode)
	poll(id, 120*time.Second)
	_, err = w.answer(id, 0)
	w.refused("a code after two minutes", err, kernel.KindConflict, kernel.ReasonClosed)
	w.stands(id, "closed", "expired")
}
