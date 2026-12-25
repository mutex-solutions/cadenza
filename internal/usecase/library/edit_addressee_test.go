package library_test

import (
	"context"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// What the owner attaches reaches the agent it is for, and no other that
// writes to the same artifact.

// edAsks is a question of the editor, about the maker's first version.
func (f *together) edAsks(t *testing.T) string {
	t.Helper()
	q, err := f.Library.Ask(ctx, f.ed, library.AskInput{ThreadID: f.art, PostID: f.firstPost(t), Text: "Round?", RetryID: "q-ed"})
	mustOK(t, err)
	return q.QuestionID
}

// Another session reads a picked-up answer as history: the words, never the
// files or what was attached. The one it was for keeps both.
func TestAnAnswerAsHistoryHasNoFiles(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	q := f.edAsks(t)
	up := f.upload(t, "Brand guide", "guide")
	pic := f.Upload("map.webp", media.TypeWebP, []byte("map-bytes"))
	send := func(text string, again bool) {
		t.Helper()
		_, err := f.Library.Answer(ctx, f.owner, q, library.AnswerInput{Text: text, Files: []media.FileRef{pic}, Artifacts: []string{up.ArtifactID}, Again: again})
		mustOK(t, err)
	}
	reads := func(who string, a library.Actor, text string, files, artifacts int) {
		t.Helper()
		st, _, err := f.Library.QuestionState(ctx, a, q)
		if err != nil || st.Answer == nil {
			t.Fatalf("%s: %+v, %v", who, st, err)
		}
		eq(t, who, []any{st.Answer.Text, len(st.Answer.Files), len(st.Answer.Artifacts)}, []any{text, files, artifacts})
	}
	send("round", false)
	reads("the asker before it picked it up", f.ed, "round", 1, 1)
	f.pickUp(t, f.ed)
	reads("the maker", f.a, "round", 0, 0)
	reads("the asker", f.ed, "round", 1, 1)

	send("square", true)
	reads("the maker while the correction waits", f.a, "round", 0, 0)
	f.pickUp(t, f.ed)
	reads("the maker after the correction", f.a, "square", 0, 0)
	reads("the asker after the correction", f.ed, "square", 1, 1)
}

// An artifact attached to a reply opens on the computer of the agent the
// reply is for: the one that asked, the one the owner chose, the one that
// made the version, also on the owner's canvas.
func TestAnAttachedArtifactOpensForWhoGetsTheReply(t *testing.T) {
	for name, c := range map[string]struct {
		canvas bool
		send   func(t *testing.T, f *together, up string) error
		maker  bool // the maker gets it, not the editor
	}{
		"an answer to the editor": {send: func(t *testing.T, f *together, up string) error {
			t.Helper()
			_, err := f.Library.Answer(ctx, f.owner, f.edAsks(t), library.AnswerInput{Text: "yes", Artifacts: []string{up}})
			return err
		}},
		"an answer sent to the maker instead": {maker: true, send: func(t *testing.T, f *together, up string) error {
			t.Helper()
			_, err := f.Library.Answer(ctx, f.owner, f.edAsks(t), library.AnswerInput{Text: "yes", SessionID: f.a.SessionID, Artifacts: []string{up}})
			return err
		}},
		"a correction for the editor": {send: func(t *testing.T, f *together, up string) error {
			t.Helper()
			q := f.edAsks(t)
			_, err := f.Library.Answer(ctx, f.owner, q, library.AnswerInput{Text: "yes"})
			mustOK(t, err)
			f.pickUp(t, f.ed)
			_, err = f.Library.Answer(ctx, f.owner, q, library.AnswerInput{Text: "no", Again: true, Artifacts: []string{up}})
			return err
		}},
		"a comment sent to the editor": {send: func(t *testing.T, f *together, up string) error {
			t.Helper()
			_, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: f.firstPost(t), Kind: librarydomain.ReplyNote, Text: "see",
				SessionID: f.ed.SessionID, Artifacts: []string{up}})
			return err
		}},
		"a comment on the editor's canvas version": {canvas: true, send: func(t *testing.T, f *together, up string) error {
			t.Helper()
			two, err := f.post(f.ed, "two", 1)
			mustOK(t, err)
			_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: two.PostID, Kind: librarydomain.ReplyNote, Text: "see", Artifacts: []string{up}})
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			var f *together
			if c.canvas {
				f, _ = canvasWith(t)
			} else {
				f = setupTogether(t)
				f.allowEdit(t, f.ed)
			}
			up := f.upload(t, "Brand guide", "guide")
			mustOK(t, c.send(t, f, up.ArtifactID))
			eq(t, "who reads it: maker, editor", []bool{readable(t, f.fixture, f.a, up.ArtifactID, kernel.KindForbidden),
				readable(t, f.fixture, f.ed, up.ArtifactID, kernel.KindForbidden)}, []bool{c.maker, !c.maker})
		})
	}
}

// Your own version of a canvas has no agent to share with.
func TestNothingToAttachForWithoutAnAgent(t *testing.T) {
	f, _ := canvasWith(t)
	up := f.upload(t, "Brand guide", "guide")
	_, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: f.firstPost(t), Kind: librarydomain.ReplyNote, Text: "see", Artifacts: []string{up.ArtifactID}})
	wantKind(t, "a note on your own version", err, kernel.KindInvalid, "no agent to share with")
}

// lockLog notes the machines and artifacts a transaction locks, in order.
type lockLog struct {
	library.Store
	locks *[]string
}

func (l lockLog) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return l.Store.InTx(ctx, func(r library.Repo) error { return fn(lockLogRepo{r, l.locks}) })
}

type lockLogRepo struct {
	library.Repo
	locks *[]string
}

func (r lockLogRepo) SubjectLive(ctx context.Context, o kernel.OwnerID, scope, id string) (bool, error) {
	*r.locks = append(*r.locks, scope+" "+id)
	return r.Repo.SubjectLive(ctx, o, scope, id)
}

func (r lockLogRepo) GetThreadForUpdate(ctx context.Context, o kernel.OwnerID, id string) (*library.Thread, error) {
	*r.locks = append(*r.locks, "artifact")
	return r.Repo.GetThreadForUpdate(ctx, o, id)
}

// locksFirst runs change with a store that notes its locks: the maker's and
// the editor's computers come first, by id. In another order two changes
// could wait for each other.
func (f *together) locksFirst(t *testing.T, change func(*library.Service) error) {
	t.Helper()
	var locks []string
	mustOK(t, change(serviceWithStore(f.fixture, lockLog{f.Store.Library(), &locks})))
	want := []string{permissiondomain.ScopeMachine + " " + f.a.MachineID, permissiondomain.ScopeMachine + " " + f.ed.MachineID}
	slices.Sort(want)
	if len(locks) < 3 || !slices.Equal(locks[:2], want) {
		t.Fatalf("locked %v, want first %v", locks, want)
	}
}

func TestAReplyLocksBothComputersFirst(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	q := f.edAsks(t)
	up := f.upload(t, "Brand guide", "guide")
	f.locksFirst(t, func(s *library.Service) error {
		_, err := s.Answer(ctx, f.owner, q, library.AnswerInput{Text: "yes", Artifacts: []string{up.ArtifactID}})
		return err
	})
}

func TestUndoingADeleteLocksBothComputersFirst(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	mustOK(t, f.Library.Delete(ctx, f.owner, f.art))
	f.locksFirst(t, func(s *library.Service) error { return s.Restore(ctx, f.owner, f.art) })
}

// The owner sends an editor's question to the maker instead. The editor that
// waits on it reads the answer once the maker has it, and acknowledging what
// it read, as `cadenza wait` does, is no error.
func TestTheAskerOfARedirectedQuestionCanWait(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	q := f.edAsks(t)
	sent, err := f.Library.Answer(ctx, f.owner, q, library.AnswerInput{Text: "yes", SessionID: f.a.SessionID})
	mustOK(t, err)
	ack := func(a library.Actor) error {
		return f.Library.Acknowledge(ctx, a, library.AckInput{ReplyIDs: []string{sent.ReplyID}})
	}
	wantKind(t, "the asker before the maker has it", ack(f.ed), kernel.KindNotFound, "")
	eq(t, "the maker picked up", len(f.pickUp(t, f.a)), 1)
	st, _, err := f.Library.QuestionState(ctx, f.ed, q)
	if err != nil || st.Answer == nil || st.Answer.ID != sent.ReplyID {
		t.Fatalf("the asker's wait: %+v, %v", st, err)
	}
	if err := ack(f.ed); err != nil {
		t.Fatalf("the asker acknowledges what wait gave it: %v", err)
	}
	wantKind(t, "a session that only reads", ack(f.reader(t)), kernel.KindNotFound, "")
}

// The notification of a question names the agent that asks it, not the one
// that made the artifact.
func TestTheNotificationNamesWhoAsks(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	theirs := f.edAsks(t)
	mine, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: f.art, Text: "Blue?", RetryID: "q1"})
	mustOK(t, err)
	for q, want := range map[string]string{theirs: "macbook", mine.QuestionID: "vm-03"} {
		info, err := f.Library.Describe(ctx, eventlogdomain.Event{Owner: f.owner, Kind: eventlogdomain.EventQuestionAsked, ThreadID: f.art, RefID: q})
		mustOK(t, err)
		eq(t, "the question's computer", info.Machine, want)
	}
}

// The owner's canvas takes versions only: an agent can't write under the
// owner's comments there.
func TestACanvasTakesNoAgentReply(t *testing.T) {
	f, _ := canvasWith(t)
	two, err := f.post(f.ed, "two", 1)
	mustOK(t, err)
	note, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: two.PostID, Kind: librarydomain.ReplyNote, Text: "look"})
	mustOK(t, err)
	wantKind(t, "a reply on the canvas", f.Library.AgentReply(ctx, f.ed, note.ReplyID, "OK"), kernel.KindForbidden, "canvas")
	v, err := f.Library.ThreadView(ctx, f.owner, f.art)
	mustOK(t, err)
	eq(t, "the comment", v.Replies[0].AgentReply, "")
}
