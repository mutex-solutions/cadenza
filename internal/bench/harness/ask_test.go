package harness

import (
	"os"
	"strings"
	"testing"
)

// A question on its own is stored with a version that says why it is asked.
// Both go to one artifact in one transaction, so the artifact and the
// session are looked up, locked and checked once, not once for each.
func TestAQuestionOnItsOwnLooksItsArtifactUpOnce(t *testing.T) {
	for _, eng := range waitEngines(os.Getenv) {
		t.Run(eng.Name, func(t *testing.T) {
			ctx := t.Context()
			s, err := open(ctx, smallOptions(t), eng, "ask")
			if err != nil {
				t.Fatal(err)
			}
			defer s.close()
			s.env.Counter.StartTrace()
			err = serveDirect(ctx, s.env.Handler, s.w.ask(s.w.probe.key, s.w.askInput(s.w.fixtureFor(0).id)))
			calls := map[string]int{}
			for _, st := range s.env.Counter.EndTrace() {
				if words := strings.Fields(st.SQL); len(words) > 2 && words[1] == "name:" {
					calls[words[2]] += int(st.Count)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			lock := 1
			if eng.Name == "sqlite" {
				lock = 0 // a transaction has the database for its writes
			}
			for name, want := range map[string]int{
				"LockThread": 0, "LockAndGetThread": lock, "GetThread": 1 - lock, "CountLiveSessions": 1, "GetPost": 0, // looked up
				"CreatePost": 1, "CreateQuestion": 1, "AppendEventForAll": 2, // stored
			} {
				if calls[name] != want {
					t.Errorf("%s ran %d times, want %d", name, calls[name], want)
				}
			}
		})
	}
}
