package cli

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

var quoted = regexp.MustCompile(`"[^"]*"|\S+`)

// The command an empty inbox names after /clear works exactly as it is
// written there.
func TestTheInboxAdviceRunsAsWritten(t *testing.T) {
	w := newWorld(t)
	w.login()
	asked, _ := w.asIn("shop", "first", "ask", "Ship Monday?", "--why", "ready", "--if-yes", "I ship", "--if-no", "I wait")
	_, err := w.Library.Answer(t.Context(), w.owner, asked["question"].(string), library.AnswerInput{Text: "yes"})
	must(t, err)
	inbox, _ := w.asIn("shop", "second", "inbox")
	step, _ := inbox["next_step"].(string)
	_, command, found := strings.Cut(step, "`cadenza ask ")
	command, _, ends := strings.Cut(command, "`")
	if !found || !ends {
		t.Fatalf("no command to ask with: %q", step)
	}
	args := []string{"ask"}
	for _, word := range quoted.FindAllString(command, -1) {
		args = append(args, strings.Trim(word, `"`))
	}
	if out, code := w.asIn("shop", "second", args...); code != 0 || out["question"] == nil || out["thread"] == asked["thread"] {
		t.Fatalf("%q: exit %d, %v %s", args, code, out, w.stderr.String())
	}
}
