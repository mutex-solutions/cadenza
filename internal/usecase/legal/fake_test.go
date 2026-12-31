package legal

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// memRepo is a hand-written in-memory Repo for the service tests.
type memRepo struct {
	mu      sync.Mutex
	reports map[string]Report
	terms   map[string][]accepted
	links   map[string]string // report by hash
	current map[string]string // hash by report
}

type accepted struct {
	version string
	at      time.Time
}

func newMemRepo() *memRepo {
	return &memRepo{reports: map[string]Report{}, terms: map[string][]accepted{}, links: map[string]string{}, current: map[string]string{}}
}

func (m *memRepo) SaveCounterLink(_ context.Context, report string, l CounterLink) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.links[l.Hash], m.current[report] = report, l.Hash
	r := m.reports[report]
	if r.Counter != nil {
		c := *r.Counter
		c.PassedOn, c.SenderShown = l.Sent, l.SenderShown
		r.Counter = &c
		m.reports[report] = r
	}
	return nil
}

func (m *memRepo) CounterLinkReport(_ context.Context, hash string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	report, ok := m.links[hash]
	if !ok {
		return "", false, kernel.NotFound("no such link")
	}
	return report, m.current[report] == hash, nil
}

func (m *memRepo) CreateReport(_ context.Context, r *Report) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reports[r.ID] = *r
	return nil
}

func (m *memRepo) GetReport(_ context.Context, id string) (*Report, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.reports[id]
	if !ok {
		return nil, kernel.NotFound("report %s not found", id)
	}
	return &r, nil
}

func (m *memRepo) UpdateReport(_ context.Context, r *Report, from string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.reports[r.ID].Status != from {
		return kernel.Conflict("report %s changed meanwhile", r.ID)
	}
	m.reports[r.ID] = *r
	return nil
}

func (m *memRepo) OpenReportsOf(_ context.Context, page string, limit int) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var open []Report
	for _, r := range m.reports {
		if r.Status == ReportReceived && (r.Path == page || strings.HasPrefix(r.Path, page+"/")) {
			open = append(open, r)
		}
	}
	sort.Slice(open, func(i, j int) bool { return open[i].CreatedAt.After(open[j].CreatedAt) })
	var ids []string
	for _, r := range open[:min(limit, len(open))] {
		ids = append(ids, r.ID)
	}
	return ids, nil
}

func (m *memRepo) CountOpenNotices(_ context.Context, page string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, r := range m.reports {
		if r.Status == ReportReceived && IsNotice(r.Reason) && (r.Path == page || strings.HasPrefix(r.Path, page+"/")) {
			n++
		}
	}
	return n, nil
}

func (r *Report) aboutNothing() bool {
	return r.Status == ReportReceived && r.Shown.Version == 0 && r.Shown.At.IsZero() && strings.HasPrefix(r.Path, "/s/")
}

func (m *memRepo) MissingReports(_ context.Context, limit int) ([]Report, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Report
	for _, r := range m.reports {
		if r.aboutNothing() {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := IsNotice(out[i].Reason), IsNotice(out[j].Reason); a != b {
			return b
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out[:min(limit, len(out))], nil
}

func (m *memRepo) CountMissingReports(ctx context.Context, limit int) (int, error) {
	rs, err := m.MissingReports(ctx, limit)
	return len(rs), err
}

func (m *memRepo) MissingReportsAfter(_ context.Context, at time.Time, id string, limit int) ([]Report, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Report
	for _, r := range m.reports {
		if r.aboutNothing() && (r.CreatedAt.After(at) || r.CreatedAt.Equal(at) && r.ID > id) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		return a.CreatedAt.Before(b.CreatedAt) || a.CreatedAt.Equal(b.CreatedAt) && a.ID < b.ID
	})
	return out[:min(limit, len(out))], nil
}

func (m *memRepo) ReportShows(_ context.Context, id, path string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.reports[id]; ok && r.aboutNothing() {
		r.Path, r.Shown.At = path, at
		m.reports[id] = r
	}
	return nil
}

func (m *memRepo) DropMissingReport(_ context.Context, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.reports[id]
	if !ok || !r.aboutNothing() {
		return false, nil
	}
	delete(m.reports, id)
	return true, nil
}

func (m *memRepo) CountOnReport(_ context.Context, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.reports[id]
	if !ok || r.Status != ReportReceived {
		return false, nil
	}
	r.More++
	m.reports[id] = r
	return true, nil
}

// ListReports has one page: the order and the paging are the store's (storetest).
func (m *memRepo) ListReports(_ context.Context, _ ReportCursor, limit int) (ReportPage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Report, 0, len(m.reports))
	for _, r := range m.reports {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return ReportPage{Reports: out[:min(limit, len(out))]}, nil
}

func (m *memRepo) DisablingReports(context.Context) ([]Takedown, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Takedown
	for _, r := range m.reports {
		if r.Disables() {
			out = append(out, Takedown{ReportID: r.ID, Path: r.Path, Status: r.Status})
		}
	}
	return out, nil
}

func (m *memRepo) CountReports(_ context.Context, now time.Time) (open, due int, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.reports {
		switch {
		case r.Status == "received":
			open++
		case r.Status == "countered" && !now.Before(r.Counter.RestoreAfter):
			due++
		}
	}
	return open, due, nil
}

func (m *memRepo) AcceptTerms(_ context.Context, subject, version string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.terms[subject] {
		if a.version == version {
			return nil
		}
	}
	m.terms[subject] = append(m.terms[subject], accepted{version, at})
	return nil
}

func (m *memRepo) AcceptedTerms(_ context.Context, subject string) (string, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	as := m.terms[subject]
	if len(as) == 0 {
		return "", time.Time{}, nil
	}
	last := as[len(as)-1]
	return last.version, last.at, nil
}
