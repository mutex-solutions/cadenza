package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// questionServer keeps the server's rules about questions in memory: how
// many one session may have open, that answered and dismissed ones can't be
// taken back, and that taking one back twice is fine.
// Every other call succeeds with an empty answer.
type questionServer struct {
	mu   sync.Mutex
	all  map[string]*heldQuestion
	open map[string]int // by session key
	most int            // the most any session had open
	// loseAnswers makes this many answers count although their response fails.
	loseAnswers int
	// failWithdraws makes this many withdraws fail and change nothing.
	failWithdraws int
}

type heldQuestion struct {
	session string
	status  string
	closed  chan struct{}
}

func newQuestionServer() *questionServer {
	return &questionServer{all: map[string]*heldQuestion{}, open: map[string]int{}}
}

func (s *questionServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	rest, ok := strings.CutPrefix(r.URL.Path, "/api/v1/questions")
	id, verb, _ := strings.Cut(strings.TrimPrefix(rest, "/"), "/")
	switch {
	case !ok:
		reply(w, http.StatusOK, struct{}{})
	case id == "":
		s.ask(w, key)
	case id == "withdraw":
		s.withdraw(w, r, key)
	case verb == "wait":
		s.wait(w, r, id)
	default: // answer, dismiss
		s.decide(w, id, map[string]string{"answer": spec.QuestionAnswered, "dismiss": spec.QuestionDismissed}[verb])
	}
}

func (s *questionServer) ask(w http.ResponseWriter, key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.open[key] >= library.MaxOpenQuestions {
		reply(w, http.StatusBadRequest, "too many questions wait")
		return
	}
	s.open[key]++
	s.most = max(s.most, s.open[key])
	id := fmt.Sprintf("q_%d", len(s.all))
	s.all[id] = &heldQuestion{session: key, status: spec.QuestionOpen, closed: make(chan struct{})}
	reply(w, http.StatusOK, spec.AskOutput{QuestionID: id})
}

func (s *questionServer) withdraw(w http.ResponseWriter, r *http.Request, key string) {
	var in spec.WithdrawInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.IDs) == 0 || len(in.IDs) > library.MaxWithdraw {
		reply(w, http.StatusBadRequest, "bad ids")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failWithdraws > 0 {
		s.failWithdraws--
		reply(w, http.StatusBadGateway, "nothing was withdrawn")
		return
	}
	var out spec.WithdrawOutput
	for _, id := range in.IDs {
		switch q := s.all[id]; {
		case q == nil || q.session != key:
			reply(w, http.StatusNotFound, id+" is not yours")
			return
		case q.status == spec.QuestionWithdrawn:
			out.Already = append(out.Already, id)
		case q.status != spec.QuestionOpen:
			reply(w, http.StatusConflict, id+" is already "+q.status)
			return
		default:
			out.Withdrawn = append(out.Withdrawn, id)
		}
	}
	for _, id := range out.Withdrawn {
		s.close(id, spec.QuestionWithdrawn)
	}
	reply(w, http.StatusOK, out)
}

func (s *questionServer) decide(w http.ResponseWriter, id, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if q := s.all[id]; q == nil || q.status != spec.QuestionOpen {
		reply(w, http.StatusConflict, id+" is not open")
		return
	}
	s.close(id, status)
	if s.loseAnswers > 0 {
		s.loseAnswers--
		reply(w, http.StatusBadGateway, "the answer counted, its response was lost")
		return
	}
	reply(w, http.StatusOK, struct{}{})
}

// close is called with mu held.
func (s *questionServer) close(id, status string) {
	q := s.all[id]
	q.status = status
	s.open[q.session]--
	close(q.closed)
}

func (s *questionServer) wait(w http.ResponseWriter, r *http.Request, id string) {
	s.mu.Lock()
	q := s.all[id]
	s.mu.Unlock()
	if r.URL.Query().Get("timeout") != "0" {
		select {
		case <-q.closed:
		case <-r.Context().Done():
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	reply(w, http.StatusOK, spec.WaitOutput{Status: q.status})
}

func reply(w http.ResponseWriter, code int, body any) {
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

// direct hands requests to a handler without a network.
type direct struct{ h http.Handler }

func (d direct) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	d.h.ServeHTTP(rec, r)
	return rec.Result(), nil
}

// worldOn is a world of one probe and two background agents on s.
func worldOn(s http.Handler) *World {
	w := &World{c: NewClient("http://bench"), run: "r", owner: "owner", probe: agent{key: "probe"},
		agents:   []agent{{key: "agent-0", threads: []string{"t_a"}}, {key: "agent-1", threads: []string{"t_b"}}},
		machines: []string{"machine-0"}, m: dataset.Manifest{Threads: []dataset.ThreadRef{{ID: "t_lib"}}, Files: []media.FileRef{{SHA256: "f"}}}}
	w.c.http = &http.Client{Transport: direct{s}, Timeout: requestTimeout}
	for i := range fixtureThreads {
		w.fixtures = append(w.fixtures, fixture{id: fmt.Sprintf("t_%d", i), posts: []string{"p_1", "p_2", "p_3"}})
	}
	return w
}

// With the full tier's samples and its background agents, no session ever
// has more questions open than the server allows, every action that needs
// questions is measured in full, and none is left open at the end.
func TestAsksOfAWholeFullRunStayUnderTheSessionLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newQuestionServer()
		w := worldOn(s)
		o := FullOptions()
		o.Only = []string{"answer", "answer-to-wait", "ask", "ask-decision", "dismiss", "wait"}
		actions, _ := measure(t.Context(), w, o.selected(), nil, o)
		for _, a := range actions {
			if a.SetupError != "" || a.Errors > 0 || a.Latency.N != o.Samples {
				t.Errorf("%s: %d samples, %d errors (%s), setup: %s", a.Name, a.Latency.N, a.Errors, a.FirstError, a.SetupError)
			}
		}
		if err := w.takeBack(context.Background(), 0); err != nil {
			t.Fatal(err)
		}
		if s.open["probe"] != 0 || s.most >= library.MaxOpenQuestions {
			t.Errorf("%d questions left open, at most %d open at once", s.open["probe"], s.most)
		}
	})
}

// An answer that counted although its response was lost leaves a question
// that can't be taken back: the others still are, and the next action runs.
func TestAQuestionClosedMeanwhileDoesNotStopTheNextAction(t *testing.T) {
	s := newQuestionServer()
	w := worldOn(s)
	s.loseAnswers = warmCalls
	for _, name := range []string{"answer", "ask"} {
		a, _ := byName(name)
		if r := probe(t.Context(), w, a, 20); r.SetupError != "" || r.Errors > 0 {
			t.Errorf("%s: %d errors (%s), setup: %s", name, r.Errors, r.FirstError, r.SetupError)
		}
	}
}

// Questions a failed withdraw left open are taken back the next time.
func TestQuestionsAFailedWithdrawLeftAreTakenBackLater(t *testing.T) {
	s := newQuestionServer()
	w := worldOn(s)
	askThree(t, w)
	s.failWithdraws = 1
	if err := w.takeBack(t.Context(), 0); err == nil || s.open["probe"] != 3 {
		t.Fatalf("the failed withdraw: %v, %d open", err, s.open["probe"])
	}
	if err := w.takeBack(t.Context(), 0); err != nil || s.open["probe"] != 0 {
		t.Fatalf("the next one: %v, %d open", err, s.open["probe"])
	}
}

// failing is s behind a server that refuses the first n calls whose path ends
// in suffix, before they change anything.
func failing(s *questionServer, suffix string, n int) http.Handler {
	var mu sync.Mutex
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		fail := n > 0 && strings.HasSuffix(r.URL.Path, suffix)
		if fail {
			n--
		}
		mu.Unlock()
		if fail {
			reply(rw, http.StatusServiceUnavailable, "out of order")
			return
		}
		s.ServeHTTP(rw, r)
	})
}

// askThree asks q_0, q_1 and q_2 as the probe.
func askThree(t *testing.T, w *World) {
	t.Helper()
	for i := range 3 {
		if _, err := w.c.Do(t.Context(), w.ask("probe", w.askAbout(w.fixtureFor(i), i)), nil); err != nil {
			t.Fatal(err)
		}
	}
}

func (s *questionServer) statuses(ids ...string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, id := range ids {
		out = append(out, s.all[id].status)
	}
	return strings.Join(out, " ")
}

// One question the owner answered meanwhile: the answer stands and the
// others are taken back.
func TestOnlyTheOpenQuestionsAreTakenBack(t *testing.T) {
	s := newQuestionServer()
	w := worldOn(s)
	askThree(t, w)
	s.loseAnswers = 1
	if _, err := w.c.Do(t.Context(), w.answer("q_1", spec.AnswerInput{Choice: "a"}), nil); err == nil {
		t.Fatal("the answer's response was not lost")
	}
	if err := w.takeBack(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	if got := s.statuses("q_0", "q_1", "q_2"); got != "withdrawn answered withdrawn" {
		t.Errorf("the questions are %s", got)
	}
}

// Taking back again what was already taken back is no conflict, as on the real server.
func TestTheStandInTakesBackAQuestionTwice(t *testing.T) {
	s := newQuestionServer()
	w := worldOn(s)
	askThree(t, w)
	if err := w.withdraw(t.Context(), "probe", []string{"q_0"}); err != nil {
		t.Fatal(err)
	}
	var out spec.WithdrawOutput
	again := Call{Method: "POST", Path: "/api/v1/questions/withdraw", Token: "probe", Body: spec.WithdrawInput{IDs: []string{"q_0", "q_1"}}}
	if _, err := w.c.Do(t.Context(), again, &out); err != nil || len(out.Already) != 1 || len(out.Withdrawn) != 1 {
		t.Errorf("again: %v, already %v, withdrawn %v", err, out.Already, out.Withdrawn)
	}
}

// Answers that fail leave the questions their setup asked open: the next
// action takes them back first, so one broken action doesn't break another.
func TestQuestionsOfABrokenActionAreTakenBackBeforeTheNext(t *testing.T) {
	s := newQuestionServer()
	w := worldOn(failing(s, "/answer", 200+warmCalls))
	a, _ := byName("answer")
	if r := probe(t.Context(), w, a, 200); r.Errors != 200 || s.open["probe"] != 200+warmCalls {
		t.Fatalf("the broken action: %d errors, %d questions left open", r.Errors, s.open["probe"])
	}
	if r := probe(t.Context(), w, a, 200); r.SetupError != "" || r.Errors > 0 {
		t.Errorf("the next one: %d errors (%s), setup: %s", r.Errors, r.FirstError, r.SetupError)
	}
}

// A setup that breaks halfway leaves the questions it had asked: the next action takes them back.
func TestQuestionsOfABrokenSetupAreTakenBackBeforeTheNext(t *testing.T) {
	s := newQuestionServer()
	fourth := 0
	w := worldOn(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/questions" {
			if fourth++; fourth == 4 {
				reply(rw, http.StatusServiceUnavailable, "out of order")
				return
			}
		}
		s.ServeHTTP(rw, r)
	}))
	a, _ := byName("answer")
	if r := probe(t.Context(), w, a, 20); r.SetupError == "" || s.open["probe"] != 3 {
		t.Fatalf("the broken setup: %q, %d questions left open", r.SetupError, s.open["probe"])
	}
	next, _ := byName("me")
	if r := probe(t.Context(), w, next, 1); r.SetupError != "" {
		t.Fatal(r.SetupError)
	}
	if got := s.statuses("q_0", "q_1", "q_2"); got != "withdrawn withdrawn withdrawn" {
		t.Errorf("the questions are %s", got)
	}
}

// Calls that fail in one lot don't stop the next lot's setup, so the report
// names the failing call and not the limit of open questions.
func TestFailedCallsOfOneLotDoNotStopTheNext(t *testing.T) {
	for _, name := range []string{"answer", "dismiss"} {
		s := newQuestionServer()
		w := worldOn(failing(s, "/"+name, 100))
		a, _ := byName(name)
		r := probe(t.Context(), w, a, 1000)
		if r.SetupError != "" || r.Errors != 100-warmCalls || r.Latency.N != 1000-r.Errors || !strings.Contains(r.FirstError, "out of order") {
			t.Errorf("%s: %d samples, %d errors (%s), setup: %s", name, r.Latency.N, r.Errors, r.FirstError, r.SetupError)
		}
	}
}

// What was measured before a later setup failed stays in the result.
func TestAFailedLaterSetupKeepsTheSamplesBeforeIt(t *testing.T) {
	setups := 0
	a := Action{Name: "x", Endpoint: "me", SetupFor: 10, Setup: func(context.Context, *World, int) error {
		if setups++; setups > 1 {
			return errors.New("refused")
		}
		return nil
	}, Call: func(*World, int) Call { return Call{Method: "GET", Path: "/api/v1/me"} }}
	if r := probe(t.Context(), worldOn(newQuestionServer()), a, 100); r.SetupError != "refused" || r.Latency.N != 10-warmCalls {
		t.Errorf("%d samples, setup: %s", r.Latency.N, r.SetupError)
	}
}

// While an agent waits for an answer, a background agent that tidies up
// leaves that question alone, however many others the session has open.
func TestTidyingUpLeavesTheQuestionAnAgentWaitsFor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newQuestionServer()
		var w *World
		w = worldOn(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/wait") {
				if err := w.takeBack(r.Context(), takeBackAt); err != nil {
					t.Error(err)
				}
			}
			s.ServeHTTP(rw, r)
		}))
		for i := range takeBackAt - 1 {
			if _, err := w.c.Do(t.Context(), w.ask("probe", w.askAbout(w.fixtureFor(i), i)), nil); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := answerToWait(t.Context(), w, 0); err != nil {
			t.Errorf("%v; the question is %s", err, s.statuses("q_49"))
		}
	})
}

// Answers that fail while an agent waits leave their questions open: they
// are taken back along the way, before the session reaches its limit.
func TestFailedLiveAnswersDoNotFillTheSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newQuestionServer()
		w := worldOn(failing(s, "/answer", 1000))
		a, _ := byName("answer-to-wait")
		r := probe(t.Context(), w, a, 400)
		if r.Errors != 400 || s.most > takeBackAt {
			t.Errorf("%d errors, at most %d questions open at once", r.Errors, s.most)
		}
		if err := w.takeBack(t.Context(), 0); err != nil || s.open["probe"] != 0 {
			t.Errorf("at the end: %v, %d open", err, s.open["probe"])
		}
	})
}
