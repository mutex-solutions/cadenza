package harness

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// What an artifact holds costs the look before its first share no statement of
// its own: versions come in pages, replies and questions in one read each.
func TestFirstShareStatements(t *testing.T) {
	t.Run("SQLite", func(t *testing.T) { firstShareStatements(t, "sqlite:"+t.TempDir()+"/first.db") })
	t.Run("Postgres", func(t *testing.T) { firstShareStatements(t, sharingPostgres(t)) })
}

func firstShareStatements(t *testing.T, path string) {
	people, _, _ := readAccounts(t, path, 0)
	owner := kernel.OwnerID(people[0].id)
	counter := sqlcount.New(time.Second)
	st, err := openSharingStore(t.Context(), path, counter.Wrap)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	lib := library.NewService(library.Deps{Store: st.Library(), Clock: kernel.SystemClock{}, Publisher: eventlog.NewBus(0)})
	statements := func(id string, versions int) int64 {
		var took []time.Duration
		var call *tracedCall
		for range 40 {
			call = traceCall()
			start := time.Now()
			got, err := lib.FirstShare(sqlcount.WithCall(t.Context(), &call.Call), library.Caller{Account: owner}, id)
			took = append(took, time.Since(start))
			if err != nil || got.Versions != versions || got.Check.State != library.CheckClean {
				t.Fatalf("%+v: %v", got, err)
			}
		}
		slices.Sort(took)
		logSQL(t, fmt.Sprintf("first share, %d versions, p50 %s, slowest %s", versions, took[len(took)/2], took[len(took)-1]), call)
		return call.Statements()
	}
	few := statements(longArtifact(t, st, owner, 2, 1, 1), 2)
	many := statements(longArtifact(t, st, owner, 200, 500, 50), 200)
	// 200 versions are seven pages of two reads each, where the short one has
	// one. Replies and questions add nothing.
	if limit := few + 2*6; many > limit {
		t.Errorf("%d statements for a long artifact, %d for a short one: want at most %d", many, few, limit)
	}
}

// longArtifact is one of owner's with that many versions, replies and questions.
func longArtifact(t *testing.T, st sharingStore, owner kernel.OwnerID, versions, replies, questions int) string {
	t.Helper()
	at := time.Unix(1700000000, 0)
	words := strings.Repeat("The quick brown fox jumps over the lazy dog, token by token. ", 35)
	th, err := library.NewOwnerArtifact(owner, librarydomain.KindCanvas, "Plan", at)
	if err != nil {
		t.Fatal(err)
	}
	err = st.Library().InTx(t.Context(), func(r library.Repo) error {
		if err := r.CreateThread(t.Context(), th); err != nil {
			return err
		}
		post := ""
		for i := range versions {
			post = kernel.NewID("p")
			if err := r.CreatePost(t.Context(), &library.Post{ID: post, Owner: owner, ThreadID: th.ID, Seq: i + 1, Title: "Plan", Summary: words,
				RetryID: post, CreatedAt: at}); err != nil {
				return err
			}
		}
		for i := range replies {
			if err := r.CreateReply(t.Context(), &library.Reply{ID: kernel.NewID("r"), Owner: owner, ThreadID: th.ID, PostID: post, Kind: librarydomain.ReplyNote,
				Text: words[:300], AgentReply: words[:300], Seq: int64(i + 1), CreatedAt: at}); err != nil {
				return err
			}
		}
		for range questions {
			id := kernel.NewID("q")
			if err := r.CreateQuestion(t.Context(), &library.Question{ID: id, Owner: owner, ThreadID: th.ID, PostID: post, Text: words[:500], TextHTML: "<p>" + words[:500] + "</p>",
				Choices: []string{"Now", "Later"}, Status: librarydomain.QuestionDismissed, RetryID: id, CreatedAt: at}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return th.ID
}
