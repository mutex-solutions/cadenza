package httpapi_test

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Files go with answers, comments and the verdict of one send over HTTP, and
// every call that hands them over says what they are for.
func TestFilesOfASendOverHTTP(t *testing.T) {
	h, owner, agent, _ := libraryHarness(t)
	var ver spec.Version
	h.mustCall(t, "GET", "/api/v1/version", "", nil, &ver)
	for _, name := range []string{spec.FeatureQueuedFiles, spec.FeatureReplyFiles} {
		if !slices.Contains(ver.Features, name) {
			t.Errorf("the version doesn't name %s", name)
		}
	}
	out := askWithPost(t, h, agent, 1)
	var review spec.AskOutput
	h.mustCall(t, "POST", "/api/v1/questions", agent, spec.AskInput{PostID: out.PostID, Text: "OK?", Review: true, RetryID: "rv"}, &review)
	file := func(name string) []media.FileRef {
		return []media.FileRef{h.Upload(name, media.TypeWebP, []byte(name))}
	}
	var sent spec.SendAnswersOutput
	h.mustCall(t, "POST", "/api/v1/threads/"+out.ThreadID+"/answers", owner, spec.SendAnswersInput{SendID: "send-0001",
		Answers:  []spec.QueuedAnswer{{QuestionID: out.QuestionIDs[0], Choice: "A", Files: file("answer.webp")}},
		Comments: []spec.QueuedComment{{PostID: out.PostID, Kind: spec.ReplyNote, Text: "see", Files: file("note.webp")}},
		Review:   &spec.QueuedReview{QuestionID: review.QuestionID, Verdict: spec.VerdictRequestChanges, PostID: out.PostID, Files: file("change.webp")}}, &sent)

	var wait spec.WaitOutput
	h.mustCall(t, "GET", "/api/v1/questions/"+out.QuestionIDs[0]+"/wait?timeout=0", agent, nil, &wait)
	var post spec.PostAnswers
	h.mustCall(t, "GET", "/api/v1/posts/"+out.PostID+"/answers?timeout=0", agent, nil, &post)
	const comment = "There is 1 comment: run `cadenza inbox`. "
	if wait.NextStep != comment+media.FilesStep(1) || len(wait.Answer.Files) != 1 || post.NextStep != comment+media.FilesStep(2) {
		t.Errorf("wait says %q, wait on the post %q", wait.NextStep, post.NextStep)
	}
	for i, want := range []string{"note.webp", "answer.webp", "change.webp"} {
		var got spec.ReplyFiles
		h.mustCall(t, "GET", "/api/v1/replies/"+sent.Replies[i].ReplyID+"/files", agent, nil, &got)
		if len(got.Files) != 1 || got.Files[0].Name != want || got.Files[0].URL == "" || got.NextStep != media.FilesStep(1) {
			t.Errorf("reply %d: %+v, want %s", i+1, got, want)
		}
	}
}
