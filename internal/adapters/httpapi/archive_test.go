package httpapi_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// An agent archives its work, the owner sees who did it and an app from
// before agents could archive brings it back as it always did.
func TestArchiveOverHTTP(t *testing.T) {
	g := newGuarded(t)
	archive := "/api/v1/threads/" + g.thread + "/archive"
	view := func() (v spec.ThreadView) {
		g.mustCall(t, "GET", "/api/v1/threads/"+g.thread, g.owner, nil, &v)
		return v
	}
	unsent := func(on bool) {
		g.mustCall(t, "POST", "/api/v1/artifacts/"+g.thread+"/unsent", g.owner, spec.UnsentInput{Unsent: on}, nil)
	}
	if code, _ := g.call(t, "POST", archive, g.author, nil, nil); code != http.StatusConflict {
		t.Fatalf("with an open question: %d", code)
	}
	g.closeQuestion(t)
	unsent(true)
	if code, e := g.call(t, "POST", archive, g.author, nil, nil); code != http.StatusConflict || e.Fix == "" {
		t.Fatalf("with unsent words: %d %+v", code, e)
	}
	unsent(false)
	g.mustCall(t, "POST", archive, g.author, nil, nil)
	if v := view(); v.Thread.Status != spec.ThreadArchived || v.ArchivedBy == nil || v.ArchivedBy.Agent != "claude-code" || v.ArchivedBy.At == 0 {
		t.Fatalf("archived: %s %+v", v.Thread.Status, v.ArchivedBy)
	}
	var page spec.LibraryPage
	g.mustCall(t, "GET", "/api/v1/library?also="+librarydomain.AlsoArchived, g.owner, nil, &page)
	if len(page.Items) != 1 || page.Items[0].ArchivedBy == nil || page.Items[0].ArchivedBy.Agent != "claude-code" {
		t.Fatalf("Archived shows %+v", page.Items)
	}
	g.mustCall(t, "POST", "/api/v1/artifacts/archived-seen", g.owner, spec.ArchivedSeenInput{Rows: []spec.ArchivedRow{{ID: g.thread, At: view().ArchivedBy.At}}}, nil)
	g.mustCall(t, "POST", "/api/v1/threads/"+g.thread+"/status", g.owner, map[string]string{"status": "active"}, nil)
	if v := view(); v.Thread.Status != spec.ThreadActive || v.ArchivedBy != nil {
		t.Fatalf("brought back: %s %+v", v.Thread.Status, v.ArchivedBy)
	}
}

// closeQuestion answers the author's open question, and the author reads the answer: both stop archiving.
func (g *guarded) closeQuestion(t *testing.T) {
	t.Helper()
	var v spec.ThreadView
	g.mustCall(t, "GET", "/api/v1/threads/"+g.thread, g.owner, nil, &v)
	for _, q := range v.Questions {
		if q.Status == spec.QuestionOpen {
			g.mustCall(t, "POST", "/api/v1/questions/"+q.ID+"/answer", g.owner, spec.AnswerInput{Text: "yes"}, nil)
		}
	}
	var got spec.ResponsesOutput
	g.mustCall(t, "GET", "/api/v1/responses", g.author, nil, &got)
	g.mustCall(t, "POST", "/api/v1/responses/ack", g.author, spec.AckInput{Cursor: got.Cursor}, nil)
}

// An artifact the owner hid looks like a missing one to an agent that
// archives it.
func TestArchivingHiddenLooksMissing(t *testing.T) {
	g := newGuarded(t)
	missing := "t_" + strings.Repeat("a", 26)
	hc, he := g.call(t, "POST", "/api/v1/threads/"+g.hidden+"/archive", g.intruder, nil, nil)
	mc, me := g.call(t, "POST", "/api/v1/threads/"+missing+"/archive", g.intruder, nil, nil)
	he.Message, me.Message = strings.ReplaceAll(he.Message, g.hidden, "ID"), strings.ReplaceAll(me.Message, missing, "ID")
	if hc != http.StatusNotFound || hc != mc || !reflect.DeepEqual(he, me) {
		t.Fatalf("hidden %d %+v, missing %d %+v", hc, he, mc, me)
	}
}

// Each setting changes on its own: an older app that sends only the days
// leaves the agents' setting as it is.
func TestRetentionSettingsChangeOnTheirOwn(t *testing.T) {
	g := newGuarded(t)
	for _, c := range []struct {
		in     map[string]any
		days   int
		others bool
	}{
		{map[string]any{"archived_days": 30}, 30, false},
		{map[string]any{"agents_archive_others": true}, 30, true},
		{map[string]any{"archived_days": 90}, 90, true},
		{map[string]any{"archived_days": 0, "agents_archive_others": false}, 0, false},
	} {
		var out spec.Retention
		g.mustCall(t, "POST", "/api/v1/retention", g.owner, c.in, &out)
		if out.ArchivedDays != c.days || out.AgentsArchiveOthers != c.others {
			t.Fatalf("%v: %+v", c.in, out)
		}
	}
	if code, _ := g.call(t, "POST", "/api/v1/retention", g.owner, map[string]any{}, nil); code != http.StatusBadRequest {
		t.Fatalf("nothing to change: %d", code)
	}
}

// Two browsers signed in with the password have no approved device. Each
// still speaks only for itself: sending the words in one says nothing about
// the words in the other.
func TestUnsentWordsInAnotherPasswordBrowserStopArchiving(t *testing.T) {
	g := newGuarded(t)
	g.closeQuestion(t)
	_, second := g.Owner(t)
	if second == g.owner {
		t.Fatal("the second sign-in is the first one")
	}
	unsent := func(token string, on bool) {
		g.mustCall(t, "POST", "/api/v1/artifacts/"+g.thread+"/unsent", token, spec.UnsentInput{Unsent: on}, nil)
	}
	unsent(g.owner, true)
	unsent(second, true)
	unsent(second, false)
	archive := "/api/v1/threads/" + g.thread + "/archive"
	if code, e := g.call(t, "POST", archive, g.author, nil, nil); code != http.StatusConflict {
		t.Fatalf("archived although the first browser still holds unsent words: %d %+v", code, e)
	}
	unsent(g.owner, false)
	g.mustCall(t, "POST", archive, g.author, nil, nil)
}
