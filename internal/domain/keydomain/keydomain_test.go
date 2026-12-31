package keydomain_test

import (
	"crypto/ed25519"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	waiting = keydomain.RequestWaiting
	sent    = keydomain.RequestSent
	live    = keydomain.RequestLive
	closed  = keydomain.RequestClosed
)

var (
	now    = time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)
	sealed = keywire.Base64(make([]byte, keywire.SealedSize))
	public = ed25519.PublicKey(make([]byte, ed25519.PublicKeySize))
)

func pairOf(pub ed25519.PublicKey) keywire.Pair {
	return keywire.Pair{Context: keywire.Context{Machine: "m_1"}, Helper: keywire.HelperID(pub), Public: pub}
}

func allowed(t *testing.T) *keydomain.Helper {
	t.Helper()
	h, err := keydomain.Pair(nil, false, pairOf(public), "statement", "sig", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Approve(keydomain.Approval{Helper: h.ID, Round: 1, SignIn: "d_0"}, now); err != nil {
		t.Fatal(err)
	}
	return h
}

// ask is what the computer signs for d, with 600 s to answer, or 120 for a code.
func ask(d keywire.Duration, kind string) keywire.Request {
	r := keywire.Request{V: keywire.Version, Kind: keywire.KindKey, ID: "kr_1", Server: "https://cadenza.test", Account: "o_1", Machine: "m_1", Helper: keywire.HelperID(public),
		Agent: "test", Session: "s_1", Asked: now.Unix(), Deadline: now.Unix() + 600, Name: "TOKEN", Method: keywire.Env,
		Fields: []keywire.Field{{Name: "TOKEN", Kind: kind, Label: "TOKEN"}}, Duration: d, Why: "a test", Argv: []string{"tool", ""}, Program: "/bin/tool",
		Folder: "/work", Suite: keywire.Suite, Key: make([]byte, 1216)}
	if kind == keywire.OTP {
		r.Deadline = now.Unix() + keywire.OTPAnswerSeconds
	}
	return r
}

// request is one of h, brought to a state in no time.
func request(t *testing.T, h *keydomain.Helper, state keydomain.RequestState, r keywire.Request) *keydomain.Request {
	t.Helper()
	body, err := keywire.EncodeRequest(r)
	if err != nil {
		t.Fatal(err)
	}
	q := keydomain.NewRequest(h, "s_1", r, string(body), "sig", now)
	if state != waiting {
		if err := q.Answer(sealed, r.Duration, "d_1", now); err != nil {
			t.Fatal(err)
		}
	}
	if state == live && (q.Check(now) != sealed || q.Sealed != "" || q.Check(now) != "") {
		t.Fatal("the answer wasn't handed out once, or stayed")
	}
	return q
}

// When each state ends by itself, to the nanosecond, and what ends it early.
func TestSettle(t *testing.T) {
	fine := func(*keydomain.Helper) {}
	blocked := func(h *keydomain.Helper) { h.State = keydomain.HelperBlocked }
	nomatch := func(h *keydomain.Helper) { h.State = keydomain.HelperNoMatch }
	replaced := func(h *keydomain.Helper) { h.Key = "another" }
	timed, once, code := ask(keywire.QuarterHour, keywire.Token), ask(keywire.Once, keywire.Token), ask(keywire.Once, keywire.OTP)
	for name, x := range map[string]struct {
		from   keydomain.RequestState
		asked  keywire.Request
		change func(*keydomain.Helper)
		live   bool
		lasts  time.Duration // until it ends by itself; 0 for at once
		result string
	}{
		"nobody asks for it":        {waiting, timed, fine, true, 30 * time.Second, "ended"},
		"not fetched":               {sent, timed, fine, true, time.Minute, "lost"},
		"a code not fetched":        {sent, code, fine, true, 15 * time.Second, "expired"},
		"once, not started":         {live, once, fine, true, time.Minute, "expired"},
		"a code not used":           {live, code, fine, true, 15 * time.Second, "expired"},
		"for a time":                {live, timed, fine, true, 15 * time.Minute, "over"},
		"blocked while waiting":     {waiting, timed, blocked, true, 0, "ended"},
		"blocked while sent":        {sent, timed, blocked, true, 0, "stopped"},
		"blocked while live":        {live, timed, blocked, true, 0, "stopped"},
		"other words":               {live, timed, nomatch, true, 0, "stopped"},
		"another identity":          {live, once, replaced, true, 0, "stopped"},
		"the session ended waiting": {waiting, timed, fine, false, 0, "ended"},
		"the session ended":         {live, timed, fine, false, 0, "stopped"},
	} {
		h := allowed(t)
		q := request(t, h, x.from, x.asked)
		x.change(h)
		if x.lasts > 0 {
			if q.Settle(h, x.live, now.Add(x.lasts-1)); q.State != x.from {
				t.Errorf("%s: over too early, %q", name, q.Result)
			}
		}
		q.Settle(h, x.live, now.Add(x.lasts))
		if q.State != closed || q.Result != x.result || q.Sealed != "" || !q.ClosedAt.Equal(now.Add(x.lasts)) {
			t.Errorf("%s: %s %q at %s with %d sealed letters, want %q", name, q.State, q.Result, q.ClosedAt.Sub(now), len(q.Sealed), x.result)
		}
		was := *q
		if q.Settle(h, false, now.Add(time.Hour)); !reflect.DeepEqual(*q, was) {
			t.Errorf("%s: a closed request changed", name)
		}
	}
}

// While its computer asks, a request waits until its deadline: ten minutes, and
// two for a code. A computer whose clock is wrong gets no more time.
func TestTheDeadline(t *testing.T) {
	for name, x := range map[string]struct {
		asked keywire.Request
		skew  int64
		lasts time.Duration
	}{
		"a key":             {ask(keywire.Once, keywire.Token), 0, 10 * time.Minute},
		"a code":            {ask(keywire.Once, keywire.OTP), 0, 2 * time.Minute},
		"a clock that runs": {ask(keywire.Once, keywire.OTP), 100, 2 * time.Minute},
		"a slow clock":      {ask(keywire.Once, keywire.OTP), -100, 20 * time.Second},
	} {
		h := allowed(t)
		x.asked.Asked += x.skew
		x.asked.Deadline += x.skew
		q := request(t, h, waiting, x.asked)
		for at := time.Duration(0); at < x.lasts; at += 10 * time.Second {
			if q.Settle(h, true, now.Add(at)); !q.Open() || q.Check(now.Add(at)) != "" {
				t.Fatalf("%s: %q after %s", name, q.Result, at)
			}
		}
		if q.Settle(h, true, now.Add(x.lasts)); q.Result != "expired" {
			t.Errorf("%s: %s %q at its deadline", name, q.State, q.Result)
		}
	}
}

func TestAnswerTakesOnlyASealedKey(t *testing.T) {
	for what, bad := range map[string]string{"nothing": "", "a byte less": keywire.Base64(make([]byte, keywire.SealedSize-1)), "a byte more": keywire.Base64(make([]byte, keywire.SealedSize+1)),
		"a line break": sealed[:80] + "\n" + sealed[80:], "padding": sealed + "=", "the key itself": "not_a_real_key"} {
		q := request(t, allowed(t), waiting, ask(keywire.Once, keywire.Token))
		if err := q.Answer(bad, keywire.Once, "d_1", now); !kernel.Is(err, kernel.KindInvalid) || q.State != waiting || q.Sealed != "" {
			t.Errorf("%s: %v, %s", what, err, q.State)
		}
	}
}

func TestWaitingCountsAgainstRequestedTime(t *testing.T) {
	for _, requested := range []keywire.Duration{keywire.QuarterHour, keywire.Hour} {
		q := request(t, allowed(t), waiting, ask(requested, keywire.Token))
		if err := q.Answer(sealed, keywire.QuarterHour, "d_1", now.Add(5*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if !q.ExpiresAt.Equal(now.Add(15 * time.Minute)) {
			t.Errorf("expires after %s", q.ExpiresAt.Sub(now))
		}
	}
}

// One use is never answered with a time; whoever asked for a time may get
// a shorter one, or one use.
func TestTheOwnersTime(t *testing.T) {
	all := []keywire.Duration{keywire.Once, keywire.QuarterHour, keywire.Hour, keywire.Day}
	for _, asked := range all {
		for _, chosen := range append(slices.Clone(all), 1, -900, 86401) {
			q := request(t, allowed(t), waiting, ask(asked, keywire.Token))
			err := q.Answer(sealed, chosen, "d_1", now)
			if want := chosen.Valid() && chosen <= asked; (err == nil) != want || (q.State == sent) != want {
				t.Errorf("asked %d, chosen %d: %v, %s", asked, chosen, err, q.State)
			}
			if err == nil && chosen != keywire.Once && !q.ExpiresAt.Equal(now.Add(time.Duration(min(asked, chosen))*time.Second)) {
				t.Errorf("%d s end at %s", chosen, q.ExpiresAt)
			}
		}
	}
}

func TestRemaining(t *testing.T) {
	for name, x := range map[string]struct {
		asked keywire.Request
		want  int64
	}{"a time": {ask(keywire.QuarterHour, keywire.Token), 890}, "once": {ask(keywire.Once, keywire.Token), 50}, "a code": {ask(keywire.Once, keywire.OTP), 5}} {
		q := request(t, allowed(t), live, x.asked)
		if got := q.Remaining(now.Add(10 * time.Second)); got != x.want {
			t.Errorf("%s: %d s left, want %d", name, got, x.want)
		}
	}
	if got := request(t, allowed(t), waiting, ask(keywire.Once, keywire.Token)).Remaining(now); got != 0 {
		t.Errorf("a waiting request has %d s left", got)
	}
}

func start(kind string, attempt int64) keywire.Statement {
	return keywire.Statement{Op: keywire.OpStart, ID: "kr_1", Attempt: attempt, Kind: kind, Method: keywire.Env, Argv: []string{"tool", ""}, Program: "/bin/tool", Folder: "/work"}
}

// One use is exactly the approved start, in its minute. A time allows any
// command, and that start once.
func TestStart(t *testing.T) {
	none, one := keydomain.Starts{}, keydomain.Starts{Last: 1, Kept: 1}
	with := func(change func(*keywire.Statement)) keywire.Statement {
		s := start(keywire.Automatic, 1)
		change(&s)
		return s
	}
	for name, x := range map[string]struct {
		d     keywire.Duration
		s     keywire.Statement
		had   keydomain.Starts
		after time.Duration
		ok    bool
	}{
		"once, as approved":           {0, start("auto", 1), none, 0, true},
		"once, late in its minute":    {0, start("auto", 1), none, time.Minute - 1, true},
		"once, a minute later":        {0, start("auto", 1), none, time.Minute, false},
		"once, any command":           {0, start("run", 1), none, 0, false},
		"once, another argument":      {0, with(func(s *keywire.Statement) { s.Argv = []string{"tool", "x"} }), none, 0, false},
		"once, other boundaries":      {0, with(func(s *keywire.Statement) { s.Argv = []string{"tool"} }), none, 0, false},
		"once, another program":       {0, with(func(s *keywire.Statement) { s.Program = "/tmp/tool" }), none, 0, false},
		"once, another folder":        {0, with(func(s *keywire.Statement) { s.Folder = "/" }), none, 0, false},
		"once, on standard input":     {0, with(func(s *keywire.Statement) { s.Method = "stdin" }), none, 0, false},
		"once, on a page":             {0, with(func(s *keywire.Statement) { s.Method = "fill" }), none, 0, false},
		"a time, as approved":         {900, start("auto", 1), none, 0, true},
		"a time, after another":       {900, start("auto", 2), one, 0, true},
		"a time, approved twice":      {900, start("auto", 2), keydomain.Starts{Last: 1, Kept: 1, Automatic: true}, 0, false},
		"a time, approved after many": {900, start("auto", 200), keydomain.Starts{Last: 150, Kept: 100}, 0, false},
		"a time, any command":         {900, with(func(s *keywire.Statement) { s.Kind, s.Argv = "run", []string{"other"} }), none, 14 * time.Minute, true},
		"a time, an unnamed command":  {900, with(func(s *keywire.Statement) { s.Kind, s.Argv, s.Program, s.Folder = "run", nil, "", "" }), none, 0, true},
		"a time, another method":      {900, with(func(s *keywire.Statement) { s.Kind, s.Method = "run", "stdin" }), none, 0, false},
		"a number seen before":        {900, start("run", 1), one, 0, false},
		"a kind nobody knows":         {900, start("again", 1), none, 0, false},
	} {
		q := request(t, allowed(t), live, ask(x.d, keywire.Token))
		err := q.Start(x.s, x.had, now.Add(x.after))
		if (err == nil) != x.ok {
			t.Errorf("%s: %v", name, err)
		}
		if used := q.State == closed && q.Result == keywire.Consumed; used != (x.ok && x.d == keywire.Once) {
			t.Errorf("%s: %s %q", name, q.State, q.Result)
		}
	}
	for _, state := range []keydomain.RequestState{waiting, sent} {
		if q := request(t, allowed(t), state, ask(0, keywire.Token)); !kernel.HasReason(q.Start(start("auto", 1), none, now), kernel.ReasonClosed) || q.State != state {
			t.Errorf("a start of a request that is %s", state)
		}
	}
}

// A key has only so many starts, and says so by a word that the command reads.
func TestAKeyHasOnlySoManyStarts(t *testing.T) {
	q := request(t, allowed(t), live, ask(900, keywire.Token))
	if err := q.Start(start("run", 2000), keydomain.Starts{Total: 1000, Last: 1000}, now); !kernel.HasReason(err, kernel.ReasonStartLimit) {
		t.Errorf("%v", err)
	}
}

// Only the first hundred starts keep their command.
func TestLaterCommandsAreNotKept(t *testing.T) {
	q := request(t, allowed(t), live, ask(900, keywire.Token))
	for kept, want := range map[int]bool{0: true, 99: true, 100: false} {
		r := keydomain.NewRun(q, start("run", 200), keydomain.Starts{Kept: kept}, now)
		if (r.Program != "" && r.Folder != "" && len(r.Argv) == 2) != want || r.Result != keywire.Unknown {
			t.Errorf("after %d: %+v", kept, r)
		}
	}
}

// A long command keeps its start, in whole letters, and says that it was cut.
func TestLongCommandIsCut(t *testing.T) {
	whole := keydomain.Run{Argv: []string{"tool", strings.Repeat("a", 79)}, Program: "/bin/tool", Folder: "/work"}
	if whole.Shorten(100); whole.Cut || whole.Text() != 99 {
		t.Errorf("a command that fits: %+v", whole)
	}
	for name, r := range map[string]keydomain.Run{
		"long last":  {Argv: []string{"tool", strings.Repeat("é", 500)}, Program: "/bin/tool", Folder: "/work"},
		"many":       {Argv: strings.Split("tool"+strings.Repeat(" a", 500), " "), Program: "/bin/tool", Folder: "/work"},
		"long paths": {Argv: []string{"tool", "a"}, Program: "/" + strings.Repeat("é", 500), Folder: "/" + strings.Repeat("é", 500)},
	} {
		before := slices.Clone(r.Argv)
		given := r.Argv
		r.Shorten(100)
		if !r.Cut || r.Text() > 100 || r.Argv[0] != "tool" || r.Program[0] != '/' || !utf8.ValidString(strings.Join(r.Argv, "")+r.Program+r.Folder) {
			t.Errorf("%s: %d bytes, %+v", name, r.Text(), r)
		}
		if !slices.Equal(given, before) {
			t.Errorf("%s: the caller's command changed", name)
		}
	}
}

func TestReport(t *testing.T) {
	report := func(result string, code int) keywire.Statement {
		return keywire.Statement{Result: result, Status: code}
	}
	for name, x := range map[string]struct {
		says     []keywire.Statement
		result   string
		code     int
		launched bool
	}{
		"nothing":                 {nil, "unknown", 0, false},
		"it runs":                 {[]keywire.Statement{report("running", 0)}, "running", 0, true},
		"it worked":               {[]keywire.Statement{report("running", 0), report("worked", 0)}, "worked", 0, true},
		"only the end arrived":    {[]keywire.Statement{report("failed", 2)}, "failed", 2, true},
		"overtaken":               {[]keywire.Statement{report("failed", 2), report("running", 0)}, "failed", 2, true},
		"a second end":            {[]keywire.Statement{report("failed", 2), report("worked", 0)}, "failed", 2, true},
		"it didn't":               {[]keywire.Statement{report("did_not_run", 0)}, "did_not_run", 0, false},
		"it ran, then it didn't":  {[]keywire.Statement{report("running", 0), report("did_not_run", 0)}, "running", 0, true},
		"it didn't, then it runs": {[]keywire.Statement{report("did_not_run", 0), report("running", 0)}, "did_not_run", 0, false},
	} {
		r := keydomain.Run{Result: keywire.Unknown}
		for _, s := range x.says {
			r.Report(s, now)
		}
		if r.Result != x.result || r.Code != x.code || r.Launched != x.launched {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestReportOfAPage(t *testing.T) {
	r := keydomain.Run{Result: keywire.Unknown}
	if r.Report(keywire.Statement{Result: keywire.DidNotRun, Reason: keywire.WrongSite, Page: "https://gitnub.com"}, now); r.Reason != keywire.WrongSite || strings.Contains(fmt.Sprintf("%+v", r), "gitnub") || !r.ReportedAt.Equal(now) {
		t.Errorf("a page that was another: %+v", r)
	}
	kept := keywire.Statement{Result: keywire.Worked, Reason: keywire.BrowserKept}
	if r.Report(kept, now) {
		t.Errorf("a browser kept what was never filled in: %+v", r)
	}
	r = keydomain.Run{Result: keywire.Unknown}
	r.Report(keywire.Statement{Result: keywire.Worked, Submitted: true}, now)
	if !r.Report(kept, now.Add(time.Hour)) || r.Report(kept, now) || r.Reason != keywire.BrowserKept || r.Result != keywire.Worked || !r.Submitted || !r.ReportedAt.Equal(now) {
		t.Errorf("the browser kept it, said after it ended: %+v", r)
	}
}

func TestASilentCommandHasNoResult(t *testing.T) {
	for result, want := range map[string]string{"running": "unknown", "worked": "worked", "did_not_run": "did_not_run"} {
		r := keydomain.Run{Result: result, ReportedAt: now}
		if early, late := r.Standing(now.Add(90*time.Second-1)), r.Standing(now.Add(90*time.Second)); early != result || late != want {
			t.Errorf("%s: %s, then %s", result, early, late)
		}
	}
}

func TestWaits(t *testing.T) {
	over := func(result string, ago time.Duration) keydomain.Past {
		return keydomain.Past{State: closed, Result: result, ClosedAt: now.Add(-ago)}
	}
	given := over("consumed", 2*time.Minute)
	given.GivenAt = now.Add(-3 * time.Minute)
	for name, x := range map[string]struct {
		past []keydomain.Past
		want time.Duration
	}{
		"nothing yet":           {nil, 0},
		"refused":               {[]keydomain.Past{over("refused", 0)}, time.Minute},
		"refused a while ago":   {[]keydomain.Past{over("refused", 20*time.Second)}, 40 * time.Second},
		"refused a minute ago":  {[]keydomain.Past{over("refused", time.Minute)}, 0},
		"ran out twice":         {[]keydomain.Past{over("expired", 10*time.Minute), over("expired", 0)}, 5 * time.Minute},
		"refused four times":    {[]keydomain.Past{over("refused", 0), over("refused", 1), over("refused", 2), over("refused", 3)}, 30 * time.Minute},
		"taken back":            {[]keydomain.Past{over("ended", 0)}, 0},
		"taken back twice":      {[]keydomain.Past{over("ended", 0), over("ended", time.Second)}, time.Minute},
		"refused after a key":   {[]keydomain.Past{over("refused", 0), given, over("refused", 9*time.Minute)}, time.Minute},
		"a key after a refusal": {[]keydomain.Past{given, over("refused", 3*time.Minute)}, 0},
		"the server's doing":    {[]keydomain.Past{over("off", 0), over("restored", 0), over("upgraded", 0)}, 0},
		"signed in themselves":  {[]keydomain.Past{over("done", 0), over("refused", time.Minute)}, 0},
		"one that waits":        {[]keydomain.Past{{State: waiting}}, 0},
	} {
		err := keydomain.Waits(x.past, now)
		var got time.Duration
		if e, ok := err.(*kernel.Error); ok { //nolint:errorlint // the rule's own error
			got = e.RetryAfter
		}
		if got != x.want || (err != nil && !kernel.HasReason(err, kernel.ReasonTooMany)) {
			t.Errorf("%s: %v, want %s", name, err, x.want)
		}
	}
}

// A computer's sessions wait together from the third request in a row that got
// no key, whichever of them asked.
func TestWaitsHere(t *testing.T) {
	over := func(result string, ago time.Duration) keydomain.Past {
		return keydomain.Past{State: closed, Result: result, ClosedAt: now.Add(-ago)}
	}
	live := keydomain.Past{State: keydomain.RequestLive, GivenAt: now.Add(-10 * time.Second)}
	no := over("refused", 0)
	for name, x := range map[string]struct {
		past []keydomain.Past
		want time.Duration
	}{
		"nothing yet":              {nil, 0},
		"refused twice":            {[]keydomain.Past{no, no}, 0},
		"refused three times":      {[]keydomain.Past{no, no, no}, time.Minute},
		"refused four times":       {[]keydomain.Past{no, no, no, over("expired", time.Second)}, 5 * time.Minute},
		"refused twelve times":     {slices.Repeat([]keydomain.Past{no}, 12), 30 * time.Minute},
		"taken back last":          {[]keydomain.Past{over("ended", 0), over("refused", 1), over("refused", 2)}, 0},
		"a day ago":                {[]keydomain.Past{no, no, over("refused", keydomain.CountedFor), over("refused", 25*time.Hour)}, 0},
		"before a key in use":      {[]keydomain.Past{no, no, live, over("refused", time.Minute), over("refused", time.Minute)}, 0},
		"since a key in use":       {[]keydomain.Past{no, no, no, live}, time.Minute},
		"before they signed in":    {[]keydomain.Past{no, no, over("done", time.Second), over("refused", time.Minute)}, 0},
		"the server was restarted": {[]keydomain.Past{over("off", 0), over("off", 0), over("off", 0)}, 0},
	} {
		err := keydomain.WaitsHere(x.past, now)
		var got time.Duration
		if e, ok := err.(*kernel.Error); ok { //nolint:errorlint // the rule's own error
			got = e.RetryAfter
		}
		if got != x.want || (err != nil && !kernel.HasReason(err, kernel.ReasonTooMany)) {
			t.Errorf("%s: %v, want %s", name, err, x.want)
		}
	}
}

// Only the sign-ins that allowed a computer last are told of its requests.
func TestApprovalsHaveALimit(t *testing.T) {
	h := allowed(t)
	for i := range 40 {
		for range 2 {
			if err := h.Approve(keydomain.Approval{Helper: h.ID, Round: 1, SignIn: fmt.Sprintf("d_%d", i)}, now); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n := len(h.ApprovedBy); n != 32 || h.ApprovedBy[31] != "d_39" || h.ApprovedBy[0] != "d_8" {
		t.Errorf("%d sign-ins: %v", n, h.ApprovedBy)
	}
}

func TestStopAndRefuse(t *testing.T) {
	for state, want := range map[keydomain.RequestState][2]string{waiting: {"refused", ""}, sent: {"stopped", kernel.ReasonJustAnswered}, live: {"stopped", kernel.ReasonJustAnswered}} {
		h := allowed(t)
		stopped, refused := request(t, h, state, ask(900, keywire.Token)), request(t, h, state, ask(900, keywire.Token))
		if err := stopped.Stop(now); err != nil || stopped.State != closed || stopped.Result != want[0] || stopped.Sealed != "" {
			t.Errorf("stop while %s: %s %q, %v", state, stopped.State, stopped.Result, err)
		}
		if err := stopped.Stop(now); !kernel.HasReason(err, kernel.ReasonClosed) {
			t.Errorf("stop twice: %v", err)
		}
		err := refused.Refuse(now)
		if want[1] == "" && (err != nil || refused.Result != keywire.Refused) || want[1] != "" && (!kernel.HasReason(err, want[1]) || refused.State != state) {
			t.Errorf("refuse while %s: %s %q, %v", state, refused.State, refused.Result, err)
		}
	}
}

// How a request ended by its computer's word, and that this is said once.
func TestEnd(t *testing.T) {
	for name, x := range map[string]struct {
		from    keydomain.RequestState
		d       keywire.Duration
		reason  string
		becomes string
	}{
		"cancelled":          {waiting, 0, keywire.EndCancel, "ended"},
		"lost while waiting": {waiting, 0, keywire.EndLost, "ended"},
		"never fetched":      {sent, 0, keywire.EndLost, "lost"},
		"never arrived":      {live, 0, keywire.EndLost, "lost"},
		"signed out":         {live, 900, keywire.EndLogout, "ended"},
		"its time was up":    {live, 900, keywire.EndDeadline, "over"},
		"its minute was up":  {live, 0, keywire.EndDeadline, "expired"},
	} {
		q := request(t, allowed(t), x.from, ask(x.d, keywire.Token))
		q.End(x.reason, now)
		q.End(keywire.EndCancel, now.Add(time.Hour))
		if q.State != closed || q.Result != x.becomes || !q.ClosedAt.Equal(now) || q.Sealed != "" || q.Check(now) != "" {
			t.Errorf("%s: %s %q", name, q.State, q.Result)
		}
	}
}

// A block and other words each start a new round, once, and only from where
// the owner looked at it.
func TestBlockAndNoMatch(t *testing.T) {
	pending := func(t *testing.T) *keydomain.Helper { h := allowed(t); h.State = keydomain.HelperPending; return h }
	for name, x := range map[string]struct {
		h     func(*testing.T) *keydomain.Helper
		do    func(h *keydomain.Helper, round int) error
		state keydomain.HelperState
	}{
		"block":              {allowed, func(h *keydomain.Helper, r int) error { return h.Block(h.ID, r, now) }, keydomain.HelperBlocked},
		"nomatch":            {allowed, func(h *keydomain.Helper, r int) error { return h.NoMatch(h.ID, r, now) }, keydomain.HelperNoMatch},
		"nomatch when it is": {pending, func(h *keydomain.Helper, r int) error { return h.NoMatch(h.ID, r, now) }, keydomain.HelperNoMatch},
	} {
		h := x.h(t)
		was := h.State
		if err := x.do(h, 0); err == nil || h.State != was {
			t.Errorf("%s of an earlier round: %v, %s", name, err, h.State)
		}
		for range 2 {
			if err := x.do(h, 1); err != nil || h.State != x.state || h.Round != 2 || !kernel.HasReason(h.MayAsk(), kernel.ReasonBlocked) {
				t.Errorf("%s: %v, %s round %d", name, err, h.State, h.Round)
			}
		}
		if err := h.Approve(keydomain.Approval{Helper: h.ID, Round: 1, Unblock: true}, now); err == nil {
			t.Errorf("%s was undone by an earlier look", name)
		}
		if err := h.Approve(keydomain.Approval{Helper: h.ID, Round: 2, Unblock: x.state == keydomain.HelperBlocked}, now); err != nil || h.MayAsk() != nil {
			t.Errorf("allowing it again after %s: %v", name, err)
		}
	}
	h := pending(t)
	if err := h.Block(h.ID, 1, now); err == nil {
		t.Error("blocked a computer nobody allowed")
	}
}

func TestARemovedIdentityNeverPairsAgain(t *testing.T) {
	h := allowed(t)
	h.Remove(now)
	if _, err := keydomain.Pair(h, true, pairOf(public), "s", "g", now); !kernel.HasReason(err, kernel.ReasonNotPaired) {
		t.Errorf("the removed identity: %v", err)
	}
	other := ed25519.PublicKey(slices.Repeat([]byte{1}, ed25519.PublicKeySize))
	next, err := keydomain.Pair(h, false, pairOf(other), "s", "g", now)
	if err != nil || next.State != keydomain.HelperPending || next.Round != 2 || len(next.ApprovedBy) != 0 || next.ID != keywire.HelperID(other) {
		t.Errorf("a fresh one: %+v, %v", next, err)
	}
}

// The computer's clock may shorten the time to answer, and never adds to it.
func TestTheComputersClockAddsNoTime(t *testing.T) {
	for off, want := range map[time.Duration]time.Duration{0: 600 * time.Second, -time.Minute: 540 * time.Second, time.Minute: 600 * time.Second} {
		asked := now.Add(off).Unix()
		q := keydomain.NewRequest(&keydomain.Helper{}, "s_1", keywire.Request{Asked: asked, Deadline: asked + 600}, "", "", now)
		if got := q.Deadline.Sub(now); got != want {
			t.Errorf("a clock %s off leaves %s, want %s", off, got, want)
		}
	}
}
