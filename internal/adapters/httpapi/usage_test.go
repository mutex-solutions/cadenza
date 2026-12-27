package httpapi_test

import (
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestFairUseStatus(t *testing.T) {
	for _, off := range []bool{false, true} {
		makeEnv := testkit.New
		if off {
			makeEnv = testkit.Internal
		}
		w := togetherOn(t, harnessFor(t, makeEnv(t), nil))
		var status, usage map[string]any
		w.mustCall(t, "GET", "/api/v1/admin/status", w.anaToken, nil, &status)
		if status["fair_use"] != !off {
			t.Errorf("off=%v fair_use=%v", off, status["fair_use"])
		}
		w.mustCall(t, "GET", "/api/v1/account/usage", w.maiToken, nil, &usage)
		limits, _ := usage["limits"].(map[string]any)
		if limits["streams"] != float64(200) || limits["copies_per_hour"] != map[bool]float64{true: 0, false: 60}[off] {
			t.Errorf("limits: %v", limits)
		}
		if !off && limits["comments_per_minute"] != float64(30) {
			t.Errorf("guest comment rate: %v", limits["comments_per_minute"])
		}
		if off && limits["comments_per_minute"] != nil {
			t.Error("guest comments still limited")
		}
		var totals map[string]any
		w.mustCall(t, "GET", "/api/v1/session/usage", w.agentKey, nil, &totals)
		if !maps.Equal(totals, map[string]any{"artifacts": float64(0), "max_artifacts": float64(0), "bytes": float64(0), "max_bytes": float64(0)}) {
			t.Errorf("agent totals: %v", totals)
		}
	}
}

func TestFairUseOffKeepsSafetyLimits(t *testing.T) {
	w := togetherOn(t, harnessFor(t, testkit.Internal(t), nil))
	for _, c := range []struct {
		method, path, token string
		n                   int
	}{
		{"POST", "/api/v1/auth/login", "", 11},
		{"POST", "/api/v1/auth/recovery", "", 11},
		{"POST", "/api/v1/pair", "", 11},
		{"POST", "/api/v1/trusted-devices/lookup", w.anaToken, 21},
		{"GET", "/api/v1/links/resolve?url=https://cadenza.test/a/t_x", "", 121},
	} {
		var code int
		for range c.n {
			code, _ = w.call(t, c.method, c.path, c.token, spec.DeviceCodeInput{Code: "AAA-AAA"}, nil)
		}
		if code != 429 {
			t.Errorf("%s: %d", c.path, code)
		}
	}
	for i := range 21 {
		_, err := w.Accounts.Invite(ctx, w.ana, account.InviteInput{Email: fmt.Sprintf("p%d@x.dev", i)})
		w.must(t, err)
	}
}

func TestFairUseOffVersions(t *testing.T) {
	w := togetherOn(t, harnessFor(t, testkit.Internal(t), nil))
	note, _ := w.sharedNote(t, w.anaToken, "Trip")
	w.place(t, w.ana, note, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	for n := 1; n <= 31; n++ {
		if code, _, e := w.save(t, note, w.maiToken, spec.NoteSaveInput{BaseVersion: n, Body: fmt.Sprint("text ", n)}); code != 200 {
			t.Fatalf("version %d: %d %v", n, code, e)
		}
	}
}

func TestSessionUsageBelongsToTheSession(t *testing.T) {
	w := newTogetherAt(t)
	bao, _ := w.Person(t, "bao")
	const path = "/api/v1/session/usage"
	for _, c := range []struct {
		owner                                    kernel.OwnerID
		artifacts, bytes, maxArtifacts, maxBytes int64
	}{{w.mai, 2, 5, 7, 1234}, {bao, 1, 6, 10, 5678}} {
		machine := w.machineOf(t, c.owner, "desk")
		key, actor := w.Session(t, machine, "s-2")
		w.must(t, w.Accounts.SetQuota(ctx, w.ana, c.owner, account.QuotaInput{MaxArtifacts: c.maxArtifacts, MaxBytes: c.maxBytes}))
		file := w.UploadAs(t, actor, "a.png", media.TypePNG, []byte(strings.Repeat("a", int(c.bytes))))
		for i := range c.artifacts {
			_, err := w.Library.SaveDraft(ctx, c.owner, library.DraftInput{Title: fmt.Sprint("Draft ", i), Body: "words", Files: []media.FileRef{file}})
			w.must(t, err)
		}
		var got map[string]int64
		w.mustCall(t, "GET", path, key, nil, &got)
		want := map[string]int64{"artifacts": c.artifacts, "bytes": c.bytes, "max_artifacts": c.maxArtifacts, "max_bytes": c.maxBytes}
		if !maps.Equal(got, want) {
			t.Errorf("session totals: got %v, want %v", got, want)
		}
		if code, _ := w.call(t, "GET", path, machine, nil, nil); code != 403 {
			t.Errorf("machine key: got %d, want 403", code)
		}
	}
}

func TestAdvertisedGuestComments(t *testing.T) {
	for _, off := range []bool{false, true} {
		env := testkit.New
		if off {
			env = testkit.Internal
		}
		w := togetherOn(t, harnessFor(t, env(t), nil))
		x := w.edits(t, w.work(t, true))
		key := w.invitedAgent(t)
		path := "/api/v1/shared-artifacts/" + x.page + "/comments"
		for i := 1; i <= 31; i++ {
			code, e := w.call(t, "POST", path, key, map[string]string{"text": fmt.Sprintf("Góp ý %d", i)}, nil)
			want := 201
			if i == 31 && !off {
				want = 429
			}
			if code != want {
				t.Errorf("off=%v comment %d: got %d, want %d: %v", off, i, code, want, e)
				break
			}
		}
		w.Clock.Advance(time.Minute)
		w.mustCall(t, "POST", path, key, map[string]string{"text": "next minute"}, nil)
	}
}

func TestGuestCommentBatchCountsOnlyNewComments(t *testing.T) {
	w := newTogetherAt(t)
	x := w.edits(t, w.work(t, false))
	key := w.invitedAgent(t)
	path := "/api/v1/threads/" + x.page + "/answers"
	send := spec.SendAnswersInput{SendID: "send-0001", Comments: []spec.QueuedComment{{PostID: x.post, Kind: spec.ReplyNote, Text: "one", SendID: "note-0001"}}}
	w.mustCall(t, "POST", path, w.maiToken, send, nil)
	w.mustCall(t, "POST", path, w.maiToken, send, nil)
	for i := range 28 {
		w.mustCall(t, "POST", "/api/v1/replies", w.maiToken, spec.ReplyInput{PostID: x.post, Kind: spec.ReplyNote, Text: fmt.Sprint(i)}, nil)
	}
	send.SendID = "send-0002"
	send.Comments = append(send.Comments, spec.QueuedComment{PostID: x.post, Kind: spec.ReplyNote, Text: "two"}, spec.QueuedComment{PostID: x.post, Kind: spec.ReplyNote, Text: "three"})
	if code, e := w.call(t, "POST", path, w.maiToken, send, nil); code != 429 {
		t.Fatalf("batch over limit: %d %v", code, e)
	}
	send.Comments = send.Comments[:2]
	send.Answers = []spec.QueuedAnswer{{QuestionID: x.question, Text: "yes"}}
	w.mustCall(t, "POST", path, w.maiToken, send, nil)
	w.mustCall(t, "POST", path, w.maiToken, send, nil)
	if code, e := w.call(t, "POST", "/api/v1/shared-artifacts/"+x.page+"/comments", key, map[string]string{"text": "31"}, nil); code != 429 {
		t.Errorf("agent after batch: %d %v", code, e)
	}
	_, v, _ := w.view(t, x.page, w.anaToken, spec.ShowsAuthors)
	if len(v.Replies) != 32 {
		t.Errorf("got %d replies, want owner's note, 30 comments and one answer", len(v.Replies))
	}
}
