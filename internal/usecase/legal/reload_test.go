package legal

import (
	"context"
	"testing"
	"testing/synctest"
)

// heldRepo stops the next read of what is down after it read, until release.
type heldRepo struct {
	*memRepo
	held, release chan struct{}
}

func (h *heldRepo) DisablingReports(ctx context.Context) ([]Takedown, error) {
	out, err := h.memRepo.DisablingReports(ctx)
	if held := h.held; held != nil {
		h.held = nil
		close(held)
		<-h.release
	}
	return out, err
}

// Two decisions at the same moment: whichever read what is down last counts,
// also when an older read is slower to finish.
func TestAnOlderReadNeverReplacesANewerDecision(t *testing.T) {
	for name, last := range map[string]struct {
		before, action string
		down           bool
	}{
		"taken down": {"", ActionDisable, true},
		"restored":   {ActionDisable, ActionRestore, false},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := context.Background()
				s, repo, _ := newService(t, "")
				report := func(url string) string {
					t.Helper()
					in := abuse()
					in.URL = url
					out, err := s.Report(ctx, in)
					if err != nil {
						t.Fatal(err)
					}
					return out.ID
				}
				decide := func(id, action string) {
					if _, err := s.Decide(ctx, id, DecideReportInput{Action: action}); err != nil {
						t.Errorf("%s: %v", action, err)
					}
				}
				other, page := report("https://"+hosts[0]+"/p/other"), report("https://"+hosts[0]+"/p/page")
				if last.before != "" {
					decide(page, last.before)
				}
				held := &heldRepo{memRepo: repo, held: make(chan struct{}), release: make(chan struct{})}
				reading := held.held
				s.d.Store = held

				go decide(other, ActionReject)
				<-reading
				go decide(page, last.action)
				synctest.Wait() // the newer decision is through, or waits for the older read
				close(held.release)
				synctest.Wait()

				if _, down := s.Disabled("/p/page"); down != last.down {
					t.Fatalf("the page is down: %v, want %v", down, last.down)
				}
			})
		})
	}
}

// goneRepo ends the caller's request once a decision is stored.
type goneRepo struct {
	*memRepo
	leave context.CancelFunc
}

func (g goneRepo) UpdateReport(ctx context.Context, r *Report, from string) error {
	defer g.leave()
	return g.memRepo.UpdateReport(ctx, r, from)
}

func (g goneRepo) DisablingReports(ctx context.Context) ([]Takedown, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return g.memRepo.DisablingReports(ctx)
}

// An admin who closes the page right after pressing leaves no page up that
// their decision took down.
func TestADecisionCountsWhenTheAdminHangsUp(t *testing.T) {
	s, repo, _ := newService(t, "")
	out, err := s.Report(context.Background(), abuse())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.d.Store = goneRepo{repo, cancel}
	if _, err := s.Decide(ctx, out.ID, DecideReportInput{Action: ActionDisable}); err != nil {
		t.Fatal(err)
	}
	if _, down := s.Disabled("/p/abc"); !down {
		t.Fatal("the page is still up")
	}
}
