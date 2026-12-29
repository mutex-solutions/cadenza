package harness

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// An agent calls wait in a loop, so it reads only what the answer takes: two
// statements for the key, one for the question and one for its answer (or,
// while it is open, its artifact). Held calls check the key again.
func TestAWaitReadsOnlyWhatItsAnswerTakes(t *testing.T) {
	for _, eng := range waitEngines(os.Getenv) {
		t.Run(eng.Name, func(t *testing.T) {
			ctx := t.Context()
			s, err := open(ctx, smallOptions(t), eng, "wait")
			if err != nil {
				t.Fatal(err)
			}
			defer s.close()
			if err := openQuestions(ctx, s.w, 2); err != nil {
				t.Fatal(err)
			}
			open, answered := "/api/v1/questions/"+s.w.queue[0], "/api/v1/questions/"+s.w.queue[1]
			send := func(c Call) {
				t.Helper()
				if err := serveDirect(ctx, s.env.Handler, c); err != nil {
					t.Fatal(err)
				}
			}
			answer := func(choice string, again bool) {
				t.Helper()
				send(Call{Method: "POST", Path: answered + "/answer", Token: s.w.owner, Body: spec.AnswerInput{Choice: choice, Again: again}})
			}
			reads := func(path, status, choice string, correction bool, want int64) {
				t.Helper()
				var out spec.WaitOutput
				took := countCall(ctx, t, s, Call{Method: "GET", Path: path, Token: s.w.probe.key, Then: func(b []byte) { err = json.Unmarshal(b, &out) }})
				if err != nil || out.Status != status || (choice != "") != (out.Answer != nil) ||
					out.Answer != nil && (out.Answer.Choice != choice || out.Answer.Correction != correction) {
					t.Fatalf("%s: %+v, answer %+v, %v", path, out, out.Answer, err)
				}
				if took != want {
					t.Errorf("%s, %s: %d statements, want %d", path, status, took, want)
				}
			}
			reads(open+"/wait?timeout=0", spec.QuestionOpen, "", false, 4)
			answer("a", false)
			reads(answered+"/wait?timeout=0", spec.QuestionAnswered, "a", false, 4)
			reads(answered+"/wait?timeout=20", spec.QuestionAnswered, "a", false, 6)
			acknowledge(ctx, t, s, answered)
			answer("b", true)
			reads(answered+"/wait?timeout=0", spec.QuestionAnswered, "b", true, 4)
		})
	}
}

// countCall sends c and counts its own statements: the server writes the words
// search looks for meanwhile, for as long as the fixtures leave it some.
func countCall(ctx context.Context, t *testing.T, s *session, c Call) int64 {
	t.Helper()
	call := new(sqlcount.Call)
	if err := serveDirect(sqlcount.WithCall(ctx, call), s.env.Handler, c); err != nil {
		t.Fatal(err)
	}
	return call.Statements()
}

// waitEngines is SQLite, and PostgreSQL only with the benchmarks' own opt-in:
// the data set wipes the database, and CADENZA_TEST_POSTGRES alone names the
// one the store tests are using.
func waitEngines(getenv func(string) string) []Engine {
	engines := []Engine{{Name: "sqlite"}}
	if url := getenv("CADENZA_TEST_POSTGRES"); url != "" && getenv(DestructiveEnv) == "1" {
		engines = append(engines, Engine{Name: "postgres", PostgresURL: url})
	}
	return engines
}

func TestAWaitsCountWipesNoDatabaseUnasked(t *testing.T) {
	const url = "postgres://localhost:5432/cadenza_test"
	for _, c := range []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"nothing set", nil, []string{"sqlite"}},
		{"the store tests' database", map[string]string{"CADENZA_TEST_POSTGRES": url}, []string{"sqlite"}},
		{"another opt-in value", map[string]string{"CADENZA_TEST_POSTGRES": url, DestructiveEnv: "0"}, []string{"sqlite"}},
		{"the opt-in alone", map[string]string{DestructiveEnv: "1"}, []string{"sqlite"}},
		{"both", map[string]string{"CADENZA_TEST_POSTGRES": url, DestructiveEnv: "1"}, []string{"sqlite", "postgres"}},
	} {
		var got []string
		for _, e := range waitEngines(func(k string) string { return c.env[k] }) {
			got = append(got, e.Name)
			if e.AllowDestructive {
				t.Errorf("%s: %s opts itself into a wipe", c.name, e.Name)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: runs on %v, want %v", c.name, got, c.want)
		}
	}
}

// acknowledge picks up the answer of the question at path, so that the next
// one corrects it.
func acknowledge(ctx context.Context, t *testing.T, s *session, path string) {
	t.Helper()
	var out spec.WaitOutput
	if _, err := s.w.c.Do(ctx, Call{Method: "GET", Path: path + "/wait?timeout=0", Token: s.w.probe.key}, &out); err != nil || out.Answer == nil {
		t.Fatalf("no answer to pick up: %+v, %v", out, err)
	}
	if _, err := s.w.c.Do(ctx, Call{Method: "POST", Path: "/api/v1/responses/ack", Token: s.w.probe.key, Body: spec.AckInput{ReplyIDs: []string{out.Answer.ID}}}, nil); err != nil {
		t.Fatal(err)
	}
}
