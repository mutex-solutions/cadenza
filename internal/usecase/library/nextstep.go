package library

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
)

// NextStep is the one sentence at the top of `cadenza inbox`, telling the
// agent what to do with what the owner sent (idea from Crit and Plannotator).
func NextStep(items []Response) string {
	if len(items) == 0 {
		return "Nothing new from the owner. Carry on."
	}
	var answers, comments, notes, sketches int
	var approved, changes bool
	for _, it := range items {
		// A verdict, or the answer to a review; the latest one wins.
		if it.Verdict != "" {
			approved = it.Verdict == librarydomain.VerdictApprove
			changes = it.Verdict == librarydomain.VerdictRequestChanges
		}
		switch it.Kind {
		case librarydomain.ReplyAnswer:
			answers++
		case librarydomain.ReplyComment:
			comments++
		case librarydomain.ReplyNote:
			notes++
		case librarydomain.ReplySketch:
			sketches++
		}
	}
	var parts []string
	if answers > 0 {
		parts = append(parts, count(answers, "answer"))
	}
	if comments > 0 {
		parts = append(parts, count(comments, "comment"))
	}
	if notes > 0 {
		parts = append(parts, count(notes, "note"))
	}
	if sketches > 0 {
		parts = append(parts, count(sketches, "sketch"))
	}
	got := ""
	if len(parts) > 0 {
		got = " The owner sent " + join(parts) + "."
	}
	switch {
	case changes:
		return "Changes requested: address every comment and note below, then post a new version with `cadenza post`." + got
	case approved:
		return "Approved: carry on with the next step." + got
	case comments > 0 || notes > 0 || sketches > 0:
		return "Read each item below and act on it; reply to comments with `cadenza reply <id> <text>` when done." + got
	default:
		return "Use the answers below and carry on." + got
	}
}

// withCorrections puts first that an answer replaces one the agent acted on.
// The mark on the item isn't enough: a CLI older than the server drops it,
// but prints this sentence.
func withCorrections(step string, items []Response) string {
	if slices.ContainsFunc(items, func(it Response) bool { return it.Correction }) {
		return "The owner corrected an answer you already had. The newer answer replaces it: redo what relied on the old one. " + step
	}
	return step
}

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	if strings.HasSuffix(noun, "ch") {
		return fmt.Sprintf("%d %ses", n, noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func join(parts []string) string {
	if len(parts) == 1 {
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}
