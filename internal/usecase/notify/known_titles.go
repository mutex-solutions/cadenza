package notify

import (
	"regexp"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
)

// knownTitle matches the titles ShowsWho can have. A held notification keeps
// its title and not what showed then, so its form has to say it.
var knownTitle = regexp.MustCompile(knownTitles())

func knownTitles() string {
	const handle = `@[a-z0-9._-]+`
	agents := []string{anAgent}
	for _, name := range accessdomain.KnownAgents {
		agents = append(agents, name)
	}
	agent := oneOf(agents...) + `(?:,? (?:agent )?of (?:` + handle + `|an invited person))?`
	whole := []string{sharedWith + "you", canOpen}
	for _, s := range []says{saysQuestion, saysWaiting, saysReview, saysPosted, saysReady, saysAccess, saysPublish, saysPage, saysSynced} {
		whole = append(whole, " "+s.long)
	}
	for _, did := range personDid {
		whole = append(whole, " "+did)
	}
	return `^(?:` + oneOf(someoneMentioned, titleDevice, titleTakedown) + `|(?:` + agent + `|` + handle + `|` + someone + `)(?:` +
		oneOf(whole...) + `| asks \d+ questions|` + oneOf(sharedWith, wantsToShare) + `(?:` + handle + `|someone)))$`
}

func oneOf(texts ...string) string {
	quoted := make([]string, len(texts))
	for i, t := range texts {
		quoted[i] = regexp.QuoteMeta(t)
	}
	return `(?:` + strings.Join(quoted, "|") + `)`
}

// namesOnlyKnown reports whether a title is one ShowsWho can have: it holds no
// word an agent or a person chose for themselves.
func namesOnlyKnown(title string) bool { return knownTitle.MatchString(title) }
