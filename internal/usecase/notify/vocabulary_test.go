package notify

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The screens and emails call it a public page (internal/kernel/words.md:
// "public page", older word "public link"). A notice a person reads must use
// the same word, so these phrases say "public page", not "public link".
func TestSharingNoticesSayPublicPage(t *testing.T) {
	for got, want := range map[string]string{
		phrasePublish: "made a public page",
		phraseSynced:  "made a public page that keeps up to date",
		bodyPublish:   "Made a public page to this.",
		bodySynced:    "Made a public page to this. It keeps up to date.",
	} {
		if got != want {
			t.Errorf("notice says %q: the word on screen is \"public page\", not \"public link\"; want %q", got, want)
		}
	}
	if got := takedownTitle(library.EventInfo{Agent: "Codex", Title: "Plan"}, true); got != "A public page of yours was taken down" {
		t.Errorf("takedown title says %q: want \"public page\"", got)
	}
	if got := takedownTitle(library.EventInfo{Agent: "Codex", Title: "Plan"}, false); got != "Your public page to “Plan” was taken down" {
		t.Errorf("takedown title says %q: want \"public page\"", got)
	}
}
