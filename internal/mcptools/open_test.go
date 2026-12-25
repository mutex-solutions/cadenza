package mcptools

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// fakeOpener answers as the server would: readable ids read, ask ids are
// Forbidden until the request is answered with decision.
type fakeOpener struct {
	list       []spec.ArtifactEntry
	readable   map[string]bool
	requestErr error
	decision   string // what RequestState answers; "" keeps it waiting
	toldNo     bool   // the owner said no before: asking answers denied at once
	waited     time.Duration
	asked      []string
}

func (f *fakeOpener) List(context.Context) (spec.ArtifactList, error) {
	return spec.ArtifactList{Artifacts: f.list}, nil
}

func (f *fakeOpener) Read(_ context.Context, id string) (spec.ArtifactContent, error) {
	if f.readable[id] {
		return spec.ArtifactContent{Artifact: spec.ArtifactEntry{ID: id}, Version: 2}, nil
	}
	for _, e := range f.list {
		if e.ID == id {
			return spec.ArtifactContent{}, kernel.Forbidden("thread %s is not readable at your access level", id)
		}
	}
	return spec.ArtifactContent{}, kernel.NotFound("thread %s not found", id)
}

func (f *fakeOpener) Request(_ context.Context, id, reason string) (spec.OpenRequestOutput, error) {
	f.asked = append(f.asked, id+": "+reason)
	if f.requestErr != nil {
		return spec.OpenRequestOutput{}, f.requestErr
	}
	if f.toldNo {
		return spec.OpenRequestOutput{Status: spec.OpenDenied, RequestID: "ar_1"}, nil
	}
	return spec.OpenRequestOutput{Status: spec.OpenWaiting, RequestID: "ar_1"}, nil
}

func (f *fakeOpener) RequestState(_ context.Context, id string, d time.Duration) (spec.OpenRequestOutput, error) {
	f.waited = d
	if f.decision == spec.OpenReadable {
		f.readable["t_"+strings.Repeat("b", 26)] = true
	}
	return spec.OpenRequestOutput{Status: orDefault(f.decision, spec.OpenWaiting), RequestID: id}, nil
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

var (
	mine  = "t_" + strings.Repeat("a", 26)
	other = "t_" + strings.Repeat("b", 26)
)

func newOpener() *fakeOpener {
	return &fakeOpener{readable: map[string]bool{mine: true}, list: []spec.ArtifactEntry{
		{ID: mine, Title: "Checkout copy rules", Access: spec.AccessRead},
		{ID: other, Title: "Pricing page", Access: spec.AccessAsk},
	}}
}

func TestOpenReadsWhatItMay(t *testing.T) {
	o := newOpener()
	got, err := Open(context.Background(), o, mine, "", 0)
	if err != nil || got.Status != spec.OpenReadable || got.Content == nil || got.Content.Artifact.ID != mine || len(o.asked) != 0 {
		t.Fatalf("readable: %+v %v (asked %v)", got, err, o.asked)
	}
}

func TestOpenAsksForWhatItMayNot(t *testing.T) {
	o := newOpener()
	got, err := Open(context.Background(), o, other, "need the prices", 0)
	if err != nil || got.Status != spec.OpenWaiting || got.RequestID != "ar_1" || got.Content != nil || got.Next == "" {
		t.Fatalf("ask: %+v %v", got, err)
	}
	if len(o.asked) != 1 || o.asked[0] != other+": need the prices" || o.waited != 0 {
		t.Fatalf("one request with the reason, no wait: %v %v", o.asked, o.waited)
	}
}

func TestOpenWaitsForTheAnswer(t *testing.T) {
	for decision, want := range map[string]string{spec.OpenReadable: spec.OpenReadable, spec.OpenExpired: spec.OpenExpired, "": spec.OpenWaiting} {
		o := newOpener()
		o.decision = decision
		got, err := Open(context.Background(), o, other, "", time.Minute)
		if want == spec.OpenWaiting && !strings.Contains(got.Next, "again later, with seconds to wait") {
			t.Errorf("a waiting request says: %s", got.Next)
		}
		if err != nil || got.Status != want || o.waited != time.Minute {
			t.Fatalf("%q: %+v %v (waited %v)", decision, got, err, o.waited)
		}
		if (want == spec.OpenReadable) != (got.Content != nil) {
			t.Fatalf("%q: content only once readable: %+v", decision, got)
		}
	}
	o := newOpener()
	o.decision = spec.OpenDenied
	if _, err := Open(context.Background(), o, other, "", time.Minute); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("a no is not allowed: %v", err)
	}
}

// Asking again after a no gets the no at once, and says asking is no use.
func TestOpenAfterANoIsToldNoAgain(t *testing.T) {
	o := newOpener()
	o.toldNo = true
	_, err := Open(context.Background(), o, other, "please", time.Minute)
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "said no to reading "+other) {
		t.Fatalf("a no stands: %v", err)
	}
	var e *kernel.Error
	if !errors.As(err, &e) || !strings.Contains(e.Fix, "asking again gets the same answer") || o.waited != 0 {
		t.Fatalf("the fix says not to ask again, with no wait: %+v (waited %v)", e, o.waited)
	}
}

func TestOpenPassesRefusalsOn(t *testing.T) {
	missing := "t_" + strings.Repeat("c", 26)
	if _, err := Open(context.Background(), newOpener(), missing, "", 0); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing: %v", err)
	}
	o := newOpener()
	o.requestErr = kernel.Forbidden("this session already has 5 access requests waiting")
	if _, err := Open(context.Background(), o, other, "", 0); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("the limit: %v", err)
	}
}

func TestOpenFindsByTitle(t *testing.T) {
	o := newOpener()
	o.list = append(o.list, spec.ArtifactEntry{ID: "t_" + strings.Repeat("d", 26), Title: "Pricing page v2"})
	if got, err := Open(context.Background(), o, "checkout COPY rules", "", 0); err != nil || got.Content.Artifact.ID != mine {
		t.Fatalf("exact title, any case: %+v %v", got, err)
	}
	if got, err := Open(context.Background(), o, "Pricing page", "", 0); err != nil || got.Status != spec.OpenWaiting {
		t.Fatalf("an exact title wins over one that contains it: %+v %v", got, err)
	}
	_, err := Open(context.Background(), o, "pricing", "", 0)
	if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), other) || !strings.Contains(err.Error(), "Pricing page v2") {
		t.Fatalf("several matches list them: %v", err)
	}
	if _, err := Open(context.Background(), o, "Nothing like it", "", 0); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("no match: %v", err)
	}
	if _, err := Open(context.Background(), o, "  ", "", 0); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("empty: %v", err)
	}
}

func TestAcknowledgementCoversRepliesAndVersions(t *testing.T) {
	out := spec.ResponsesOutput{Cursor: 7, Updates: []spec.ArtifactUpdate{{ArtifactVersion: spec.ArtifactVersion{ArtifactID: mine, Version: 4}}}}
	in := Acknowledgement(out)
	if in.Cursor != 7 || len(in.Versions) != 1 || in.Versions[0].ArtifactID != mine || in.Versions[0].Version != 4 {
		t.Fatalf("%+v", in)
	}
}
