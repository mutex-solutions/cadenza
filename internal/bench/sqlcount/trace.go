package sqlcount

import (
	"crypto/sha256"
	"database/sql/driver"
	"fmt"
	"sync"
)

// Execution describes a driver call without exposing its arguments.
type Execution struct {
	SQL            string
	Repeated       bool // same SQL and arguments earlier in this call
	NoRowsAffected bool
}

type callTrace struct {
	mu   sync.Mutex
	seen map[[sha256.Size]byte]bool
}

func (c *Call) record(query string, args []driver.NamedValue, res driver.Result) {
	if c == nil || c.Trace == nil {
		return
	}
	t := &c.trace
	h := sha256.New()
	fmt.Fprintf(h, "%q", query)
	for _, arg := range args {
		fmt.Fprintf(h, " %d:%q:%T:%#v", arg.Ordinal, arg.Name, arg.Value, arg.Value)
	}
	var key [sha256.Size]byte
	h.Sum(key[:0])
	e := Execution{SQL: query}
	if res != nil {
		n, err := res.RowsAffected()
		e.NoRowsAffected = err == nil && n == 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.seen == nil {
		t.seen = make(map[[sha256.Size]byte]bool)
	}
	e.Repeated = t.seen[key]
	t.seen[key] = true
	c.Trace(e)
}
