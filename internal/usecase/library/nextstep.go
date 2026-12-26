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
	for _, it := range items {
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
	changes, approved := verdicts(items)
	switch {
	case len(changes) == 1:
		return "Changes requested: address every comment and note below, then post a new version with `cadenza post --artifact " + changes[0] + "`." + got
	case len(changes) > 1:
		return "Changes requested: address every comment and note below, then post a new version of each with `cadenza post --artifact <id>`: " +
			join(changes) + "." + got
	case approved:
		return "Approved: carry on with the next step." + got
	case comments > 0 || notes > 0 || sketches > 0:
		return "Read each item below and act on it; reply to comments with `cadenza reply <id> <text>` when done." + got
	default:
		return "Use the answers below and carry on." + got
	}
}

// verdicts are the artifacts whose latest verdict (or answer to a review)
// asks for changes, and whether another one's approves.
func verdicts(items []Response) (changes []string, approved bool) {
	latest := map[string]string{}
	var artifacts []string
	for _, it := range items {
		if it.Verdict == "" {
			continue
		}
		if latest[it.ThreadID] == "" {
			artifacts = append(artifacts, it.ThreadID)
		}
		latest[it.ThreadID] = it.Verdict
	}
	for _, id := range artifacts {
		switch latest[id] {
		case librarydomain.VerdictRequestChanges:
			changes = append(changes, id)
		case librarydomain.VerdictApprove:
			approved = true
		}
	}
	return changes, approved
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

// filesIn is how many files came with items.
func filesIn(items []Response) int {
	n := 0
	for _, it := range items {
		n += len(it.Files)
	}
	return n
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
