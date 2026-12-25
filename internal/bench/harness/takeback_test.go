package harness

import (
	"context"
	"encoding/json"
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
// many one session may have open, and that closed ones can't be taken back.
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
	for _, id := range in.IDs {
		if q := s.all[id]; q == nil || q.session != key {
			reply(w, http.StatusNotFound, id+" is not yours")
			return
		} else if q.status != spec.QuestionOpen {
			reply(w, http.StatusConflict, id+" is already "+q.status)
			return
		}
	}
	for _, id := range in.IDs {
		s.close(id, spec.QuestionWithdrawn)
	}
	reply(w, http.StatusOK, spec.WithdrawOutput{Withdrawn: in.IDs})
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
	for i := range 3 {
		if _, err := w.c.Do(t.Context(), w.ask("probe", w.askAbout(w.fixtureFor(i), i)), nil); err != nil {
			t.Fatal(err)
		}
	}
	s.failWithdraws = 1
	if err := w.takeBack(t.Context(), 0); err == nil || s.open["probe"] != 3 {
		t.Fatalf("the failed withdraw: %v, %d open", err, s.open["probe"])
	}
	if err := w.takeBack(t.Context(), 0); err != nil || s.open["probe"] != 0 {
		t.Fatalf("the next one: %v, %d open", err, s.open["probe"])
	}
}
