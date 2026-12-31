package mcptools

import (
	"slices"
	"strings"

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
	var all, files []string
	for _, it := range out.Items {
		var from []string
		if it.Answer != nil {
			from = media.SentBy(it.Answer.From, len(it.Answer.Files))
		}
		all = append(all, from...)
		if brief && (it.PickedUp || it.Status == spec.QuestionOpen || it.Status == spec.QuestionWithdrawn) {
			continue
		}
		it.PickedUp = false
		files = append(files, from...)
		items = append(items, it)
	}
	out.Items = items
	if brief {
		// What comes before the files stays with an answer it can be about.
		step := strings.TrimSpace(strings.TrimSuffix(out.NextStep, media.FilesStepFrom(all)))
		if !slices.ContainsFunc(items, func(it spec.PostAnswer) bool { return it.Answer != nil }) {
			step = ""
		}
		out.NextStep = media.WithFilesStep(step, files)
	}
	return out
}
