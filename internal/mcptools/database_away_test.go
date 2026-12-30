package mcptools

import (
	"errors"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// An agent hears that waiting helps, and not where the database is.
func TestErrorTextOfADatabaseThatIsAway(t *testing.T) {
	away := kernel.Unavailable("the server's database is not available right now").WithFix("try again shortly").WithReason(kernel.ReasonDatabaseAway)
	away.Err = errors.New("dial tcp 10.0.0.5:5432: connection refused")
	if s := errorText(away); !strings.Contains(s, "not available right now (fix: try again shortly)") || strings.Contains(s, "10.0.0.5") {
		t.Fatal(s)
	}
}
