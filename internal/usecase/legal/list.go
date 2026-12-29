package legal

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// maxListed is the most reports one page of the operator's list has, and
// what a caller that names no limit gets.
const maxListed = 500

// ReportCursor is where a page of reports ends: the last one's place in the
// list's order, when it arrived and its id. The zero cursor is before all.
type ReportCursor struct {
	Place     int
	CreatedAt int64
	ID        string
}

// ReportPage is one page of reports from the store.
type ReportPage struct {
	Reports []Report
	Next    *ReportCursor // nil on the last page
	// Pending and Decided count every report, not only this page's: those an
	// admin can still decide, and those that are closed.
	Pending, Decided int
}

// String encodes the cursor; it is opaque to clients.
func (c ReportCursor) String() string {
	return base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, "%d:%d:%s", c.Place, c.CreatedAt, c.ID))
}

// parseReportCursor decodes a cursor from String; "" is the first page.
func parseReportCursor(s string) (ReportCursor, error) {
	if s == "" {
		return ReportCursor{}, nil
	}
	bad := kernel.Invalid("the cursor is not one this server made").WithFix("start again from the first page, without a cursor")
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return ReportCursor{}, bad
	}
	parts := strings.SplitN(string(raw), ":", 3)
	if len(parts) != 3 || !kernel.HasPrefix(parts[2], "rp") {
		return ReportCursor{}, bad
	}
	place, err := strconv.Atoi(parts[0])
	if err != nil {
		return ReportCursor{}, bad
	}
	at, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return ReportCursor{}, bad
	}
	return ReportCursor{Place: place, CreatedAt: at, ID: parts[2]}, nil
}

// listed checks the page size a caller asks for; none is the largest.
func listed(limit int) (int, error) {
	switch {
	case limit == 0:
		return maxListed, nil
	case limit < 0 || limit > maxListed:
		return 0, kernel.Invalid("limit must be between 1 and %d", maxListed)
	}
	return limit, nil
}
