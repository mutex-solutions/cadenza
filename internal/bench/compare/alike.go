package compare

import (
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

// libraryEndpoint is the one endpoint whose reads go through what the owner
// received (Shared with you).
const libraryEndpoint = "library"

// alike reports whether run r measured an action of engine e on a library
// like e's. When the generated library gets another number of received
// copies, the library pages read more than before without the server being
// any slower: such runs say nothing about them. Every other action is still
// compared, and the budgets hold for all.
func alike(r result.Run, e result.Engine, a result.Action) bool {
	if a.Endpoint != libraryEndpoint {
		return true
	}
	for _, x := range r.Engines {
		if x.Name == e.Name {
			return x.Dataset.Copies == e.Dataset.Copies
		}
	}
	return true
}

func runsAlike(runs []result.Run, e result.Engine, a result.Action) []result.Run {
	var out []result.Run
	for _, r := range runs {
		if alike(r, e, a) {
			out = append(out, r)
		}
	}
	return out
}

func (r *Report) addNotCompared(engine, action string, received int) {
	r.NotCompared = append(r.NotCompared, fmt.Sprintf("%s: %s is not compared with earlier runs: this library has another number of "+
		"received copies (%d). Its budget is still checked", engine, action, received))
}
