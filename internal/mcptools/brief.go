package mcptools

import (
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// ShownAnswers is what a wait on a post shows of its state. A brief one leaves
// out, while a question is open, everything the agent knows already: what is
// still open, what it took back, and the answers it got before. The wait that
// ends with every question closed shows them all.
func ShownAnswers(out spec.PostAnswers, brief bool) spec.PostAnswers {
	brief = brief && out.Status == spec.AnswersOpen
	items := make([]spec.PostAnswer, 0, len(out.Items))
	var files []string
	for _, it := range out.Items {
		if brief && (it.PickedUp || it.Status == spec.QuestionOpen || it.Status == spec.QuestionWithdrawn) {
			continue
		}
		it.PickedUp = false
		if it.Answer != nil {
			files = append(files, media.SentBy(it.Answer.From, len(it.Answer.Files))...)
		}
		items = append(items, it)
	}
	out.Items = items
	if brief {
		out.NextStep = media.FilesStepFrom(files)
	}
	return out
}
