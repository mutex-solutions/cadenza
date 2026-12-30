package legal

import (
	"context"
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

// List is one page of reports for the operator, the ones to decide first. Of
// a long page it has only the beginning.
func (s *Service) List(ctx context.Context, q ReportsQuery) (ReportList, error) {
	return s.list(ctx, q, "")
}

func (s *Service) list(ctx context.Context, q ReportsQuery, admin kernel.OwnerID) (ReportList, error) {
	after, err := parseReportCursor(q.Cursor)
	if err != nil {
		return ReportList{}, err
	}
	limit, err := listed(q.Limit)
	if err != nil {
		return ReportList{}, err
	}
	page, err := s.d.Store.ListReports(ctx, after, limit)
	if err != nil {
		return ReportList{}, err
	}
	out := ReportList{Reports: make([]OperatorReport, 0, len(page.Reports)), Pending: page.Pending, Decided: page.Decided}
	if page.Next != nil {
		out.Next = page.Next.String()
	}
	legacy := map[string]bool{}
	for i := range page.Reports {
		r := &page.Reports[i]
		whole := r.Shown.Summary
		r.Shown.Summary = kernel.ClipChars(whole, ListedText)
		listed := toSpec(*r)
		if admin != "" {
			mine, known := legacy[r.Path]
			if !known || r.PageOwner != nil {
				mine, err = s.ownPage(ctx, admin, r)
				if err != nil {
					return ReportList{}, err
				}
				if r.PageOwner == nil {
					legacy[r.Path] = mine
				}
			}
			if mine {
				hideReporter(&listed)
			}
		}
		if listed.Shown != nil {
			listed.Shown.Cut = r.Shown.Summary != whole
		}
		out.Reports = append(out.Reports, listed)
	}
	return out, nil
}

// ListAs is List for one admin. Of a report about that admin's own page,
// while another admin can decide it, it leaves out who sent it and their
// words, which can say it too.
func (s *Service) ListAs(ctx context.Context, admin kernel.OwnerID, q ReportsQuery) (ReportList, error) {
	other, err := s.otherAdmin(ctx, admin)
	if err != nil {
		return ReportList{}, err
	}
	if !other {
		admin = ""
	}
	return s.list(ctx, q, admin)
}

// hideReporter leaves out of a report about an admin's own page who sent it,
// and their words and the deciding admin's note, which can say it too. The
// counter-notice, with its sender's address, is for the admins who decide.
func hideReporter(r *OperatorReport) {
	r.Counter = nil
	r.Own, r.Name, r.Email, r.Details, r.Signature, r.Note = true, "", "", "", "", ""
}

// ViewAs is one report for one admin, with all of the page's text. It hides
// what ListAs hides.
func (s *Service) ViewAs(ctx context.Context, admin kernel.OwnerID, id string) (OperatorReport, error) {
	r, err := s.get(ctx, id)
	if err != nil {
		return OperatorReport{}, err
	}
	out := toSpec(*r)
	other, err := s.otherAdmin(ctx, admin)
	if err != nil || !other {
		return out, err
	}
	own, err := s.ownPage(ctx, admin, r)
	if err != nil {
		return OperatorReport{}, err
	}
	if own {
		hideReporter(&out)
	}
	return out, nil
}
