package e2e

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The owner sends one answer with a file in "send all": the agent reads what
// the file is for, has it on its disk, and gets it again by the reply's id.
func TestAFileSentWithAllAnswersReachesTheAgentEndToEnd(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	s.mustCadenza("setup")
	s.file("plan.md", []byte("# Checkout"))
	show := s.mustCadenza("post", "--title", "Checkout", "plan.md")
	ask := s.mustCadenza("ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "Keep the promo field?",
		"--choice", "yes", "--choice", "no", "--about", show["post"].(string))
	photo := []byte("RIFF\x00\x00\x00\x00WEBPVP8 photo-from-the-phone")
	ref := uploadAsOwner(t, s, "photo.webp", photo)
	var sent spec.SendAnswersOutput
	s.api("POST", "/api/v1/threads/"+show["thread"].(string)+"/answers", spec.SendAnswersInput{SendID: "send-0001",
		Answers: []spec.QueuedAnswer{{QuestionID: ask["question"].(string), Choice: "yes", Files: []media.FileRef{ref}}}}, &sent)

	saved := func(what string, file any) {
		t.Helper()
		path, _ := file.(map[string]any)["path"].(string)
		if got, err := os.ReadFile(filepath.Join(s.dir, "work", path)); err != nil || !bytes.Equal(got, photo) {
			t.Errorf("%s: the photo isn't on the agent's computer: %v", what, err)
		}
	}
	wait := s.mustCadenza("wait", ask["question"].(string), "--timeout", "5s")
	saved("wait", wait["answer"].(map[string]any)["files"].([]any)[0])
	if wait["next_step"] != media.FilesStep(1) {
		t.Errorf("wait says %v", wait["next_step"])
	}
	if err := os.RemoveAll(filepath.Join(s.dir, "work", ".cadenza")); err != nil {
		t.Fatal(err)
	}
	again := s.mustCadenza("files", sent.Replies[0].ReplyID)
	saved("files", again["files"].([]any)[0])
	if again["next_step"] != media.FilesStep(1) {
		t.Errorf("files says %v", again["next_step"])
	}
}
