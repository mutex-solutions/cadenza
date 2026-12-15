package compare

import "github.com/mutex-solutions/cadenza/internal/bench/result"

// Compare judges head runs against base runs with no health checks or
// history, the shape most tests need.
func Compare(base, head []result.Run) Report {
	return Judge(Inputs{Base: base, Head: head})
}
