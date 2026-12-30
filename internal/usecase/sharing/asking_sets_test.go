package sharing_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// countedCan counts the questions what a source can do.
type countedCan struct {
	*across
	asked atomic.Int32
}

func (r *countedCan) Can(ctx context.Context, c sharing.Conn) (sharing.ShareHostCan, error) {
	r.asked.Add(1)
	return r.across.Can(ctx, c)
}

// Whether a source can set a page is asked within the same minute as anything
// else. A page is switched off all the same once the minute is spent.
func TestSettingAPageSharesTheMinuteOfQuestions(t *testing.T) {
	f, _, w, h := twoServers(t)
	source := &countedCan{across: w}
	home := testService(f, f.Store.Sharing(), source)
	c, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	set := func(on bool) error {
		got, err := home.SetPage(ctx, f.ana, c.ID, sharing.CopySetInput{On: &on})
		if err == nil && got.Off == on {
			t.Errorf("the page is off: %v, want on: %v", got.Off, on)
		}
		return err
	}
	before := source.asked.Load()
	must(t, set(true))
	if n := source.asked.Load() - before; n != 1 {
		t.Fatalf("one set asked %d times", n)
	}
	for {
		if _, err = home.HostCan(ctx, f.ana, h.ID); err != nil {
			break
		}
	}
	wantKind(t, err, kernel.KindRateLimited, "one question more")
	before = source.asked.Load()
	wantKind(t, set(true), kernel.KindRateLimited, "a set once the minute is spent")
	_, err = home.RenewPage(ctx, f.ana, c.ID, "")
	wantKind(t, err, kernel.KindRateLimited, "a new link once the minute is spent")
	_, err = home.CopyLink(ctx, f.ana, f.artifact, sharing.CopyLinkInput{HostID: h.ID, SendID: "press-0001"})
	wantKind(t, err, kernel.KindRateLimited, "a copy by link once the minute is spent")
	_, err = home.TellPage(ctx, f.ana, c.ID, sharing.PageTellInput{To: "@bao"})
	wantKind(t, err, kernel.KindRateLimited, "telling once the minute is spent")
	must(t, set(false))
	if n := source.asked.Load() - before; n != 0 {
		t.Errorf("the source was asked %d times past the minute", n)
	}
	f.Clock.Advance(time.Minute)
	must(t, set(true))
}

// This server says what it can do itself every time.
func TestSettingAPageHereHasNoMinute(t *testing.T) {
	f := setup(t)
	own, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	c, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: own.ID})
	must(t, err)
	for i := range sharing.HostAsksPerMinute + 5 {
		name, on := fmt.Sprint("name ", i), i%2 == 0
		_, err := f.Sharing.SetPage(ctx, f.ana, c.ID, sharing.CopySetInput{Name: &name, On: &on})
		must(t, err)
	}
}
