package notify

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// says is what happened, as said after "An agent" or the agent's name. A lock
// screen shows about 40 letters of a title, so short is what stands before the
// computer: "Claude Code asks on “laptop”".
type says struct {
	long  string
	short string // "" for long
}

var (
	saysQuestion = says{"asks a question", "asks"}
	saysWaiting  = says{"is waiting for your answer", "waits"}
	saysReview   = says{long: "wants your OK"}
	saysPosted   = says{"posted work to look at", "posted"}
	saysReady    = says{"has finished", "finished"}
	saysAccess   = says{long: "asks for access"}
	saysPublish  = says{long: "asks to publish something"}
	saysPage     = says{long: "made a public page"}
	saysSynced   = says{"made a public page that keeps up to date", "made a public page"}
)

// mentionAsked is library.EventInfo's Mention for a question about somebody named.
const mentionAsked = "asked"

const (
	anAgent          = "An agent"
	someone          = "Someone"
	someoneMentioned = "Someone mentioned you in something"
	wantsToShare     = " wants to share something with "
	sharedWith       = " shared something with "
	canOpen          = " can now open something you shared"
	titleDevice      = "New sign-in to your Cadenza account"
	titleTakedown    = "A public page of yours was taken down"

	bodyPrivate = "Open Cadenza to see it."
	// bodyOpenRequest never offers to approve: the app does that.
	bodyOpenRequest = "Open the request to answer."
	bodySynced      = "It keeps up to date."
	// bodyTakedown says where the way to answer is: the link itself.
	bodyTakedown = "Open the link to see why and to send a counter-notice."
)

// note is a notification before the owner's settings shape it.
type note struct {
	kind   string
	info   library.EventInfo
	says   says
	then   string // a sentence after the place or the title
	unless string // a kind whose own notification replaces this one when it is on
	came   bool   // somebody can open the owner's artifact now
}

// questionNote is a question's notification: a review asks for your OK.
func questionNote(info library.EventInfo) note {
	switch {
	case info.Review:
		return note{kind: notifydomain.KindReview, info: info, says: saysReview}
	case info.Waiting:
		return note{kind: notifydomain.KindQuestion, info: info, says: saysWaiting}
	case info.Questions > 1:
		// Questions sent together notify once, and say how many they are.
		return note{kind: notifydomain.KindQuestion, info: info, says: says{long: "asks " + strconv.Itoa(info.Questions) + " questions"}}
	}
	return note{kind: notifydomain.KindQuestion, info: info, says: saysQuestion}
}

// requestNote is the notification of a request to open or to publish an artifact.
func requestNote(event string, info library.EventInfo) note {
	n := note{kind: notifydomain.KindRequest, info: info, says: saysAccess, then: bodyOpenRequest}
	if event == eventlogdomain.EventPublishRequested {
		n.says = saysPublish
	}
	return n
}

func publishNote(info library.EventInfo) note {
	n := note{kind: notifydomain.KindPublish, info: info, says: saysPage}
	if info.Synced {
		n.says, n.then = saysSynced, bodySynced
	}
	return n
}

// SharedPath is Shared with you in the apps: a shared copy is not an
// artifact, so its notification opens that screen.
const SharedPath = "/shared"

// message is the notification as shows (notifydomain.Shows*) lets it be.
func (n note) message(shows string) Message {
	msg := Message{Kind: n.kind, ThreadID: n.info.ThreadID, shared: n.info.Owner != "", Titled: shows != notifydomain.ShowsNothing}
	if n.info.ThreadID != "" {
		msg.URL = ArtifactPath(n.info.ThreadID)
	}
	switch n.kind {
	case notifydomain.KindDevice:
		msg.Title, msg.Body, msg.URL, msg.Titled = titleDevice, "If this wasn't you, sign that device out in Settings.", "/settings", false
		return msg
	case notifydomain.KindTakedown:
		msg.Title, msg.Body = titleTakedown, titled(n.info, shows, bodyTakedown)
		return msg
	case notifydomain.KindShared:
		if n.info.Owner == "" && !n.came && n.info.Did == "" && n.info.Mention == "" {
			msg.ThreadID, msg.URL = "", SharedPath
		}
		msg.Title, msg.Body = cut(n.personTitle(shows), titleLetters), titled(n.info, shows, "")
		return msg
	}
	switch shows {
	case notifydomain.ShowsWho:
		msg.Title, msg.Body = known(n.info.Agent, anAgent)+" "+n.says.long, n.place()
	case notifydomain.ShowsEverything:
		msg.Title, msg.Body = n.info.Agent.Name+" "+n.says.shortly()+n.where(), titled(n.info, shows, n.then)
		if q := n.info.Question; q != "" {
			msg.Body, msg.logged = withRoom(q, n.info.Title), msg.Body
		}
	default:
		msg.Title, msg.Body = anAgent+" "+n.says.long, bodyPrivate
		if n.kind == notifydomain.KindRequest {
			msg.Body = n.then
		}
	}
	msg.Title, msg.Body = cut(msg.Title, titleLetters), cut(msg.Body, bodyLetters)
	return msg
}

// logBody is the body the delivery log keeps.
func (msg Message) logBody() string {
	if msg.logged != "" {
		return msg.logged
	}
	return msg.Body
}

func (s says) shortly() string {
	if s.short != "" {
		return s.short
	}
	return s.long
}

// where ends a title that names your computer, or for somebody else's
// artifact its owner, whose computers are not yours to know.
func (n note) where() string {
	switch {
	case n.info.Owner != "":
		return " · shared by " + n.info.SharedBy.Name
	case computer(n.info.Machine) != "":
		return " on " + computer(n.info.Machine)
	}
	return ""
}

// quoteSigns are all that look like the end of a quote.
var quoteSigns = regexp.MustCompile(`["\x{02ba}\x{02dd}\x{02ee}\x{201c}-\x{201f}\x{2033}\x{2036}\x{275d}\x{275e}\x{301d}-\x{301f}\x{ff02}]`)

// computer is a computer's name in quotes, "" if it has none. A program may have
// suggested it, so no sign of it ends the quote and reads as Cadenza's own words.
func computer(name string) string {
	name = strings.TrimLeftFunc(kernel.CleanName(kernel.SeenSigns(name)), unicode.IsMark)
	if name == "" {
		return ""
	}
	return "“" + quoteSigns.ReplaceAllString(name, "'") + "”"
}

// known names w where who and where show: push services read that, so never in
// words an agent or a person chose for themselves.
func known(w library.Who, nobody string) string {
	if w.Known != "" {
		return w.Known
	}
	return nobody
}

// place is where as a sentence, before what follows it. It is part of
// ShowsWho, so a person is their @name.
func (n note) place() string {
	at, on := bodyPrivate, computer(n.info.Machine)
	switch {
	case n.info.Owner != "":
		at = "In something " + known(n.info.SharedBy, "someone") + " shared."
	case on != "":
		at = "On " + on + "."
	case n.then != "":
		return n.then
	}
	return strings.TrimSpace(at + " " + n.then)
}

// titled is the body that names the artifact where everything shows, and what
// follows its title; without a title only what follows.
func titled(info library.EventInfo, shows, then string) string {
	title := cut(info.Title, bodyLetters-utf8.RuneCountInString(then)-len(". "))
	switch {
	case shows != notifydomain.ShowsEverything || title == "":
		if then == "" {
			return bodyPrivate
		}
		return then
	case then == "":
		return title
	case strings.ContainsRune(".?!…", lastRune(title)):
		return title + " " + then
	}
	return title + ". " + then
}

func lastRune(s string) rune {
	r, _ := utf8.DecodeLastRuneInString(s)
	return r
}

// withRoom is a question, with the title after it where a lock screen has room
// for both. An artifact made for its question is often titled with it.
func withRoom(question, title string) string {
	name := strings.TrimSuffix(kernel.CleanName(title), "…")
	both := question + " · " + name
	if name == "" || strings.Contains(question, name) || utf8.RuneCountInString(both) > lockScreenLetters {
		return question
	}
	return both
}

// personTitle is what a person did, or an agent for one: "Mai shared something
// with you", "Khoa can now open something you shared".
func (n note) personTitle(shows string) string {
	by, whom := n.info.Agent, "@"+n.info.Handle
	if n.info.Mention == "" && n.info.Did == "" && !n.came && n.info.Owner != "" {
		by = n.info.SharedBy
	}
	who := by.Name
	switch shows {
	case notifydomain.ShowsNothing:
		who, whom = someone, "someone"
	case notifydomain.ShowsWho:
		who = known(by, someone)
	}
	switch {
	case n.info.Mention == library.MentionRef:
		return someoneMentioned
	case n.info.Mention == mentionAsked:
		return who + wantsToShare + whom
	case n.info.Mention != "":
		return who + sharedWith + whom
	case personDid[n.info.Did] != "":
		return who + " " + personDid[n.info.Did]
	case n.came:
		return who + canOpen
	}
	return who + sharedWith + "you"
}

// ArtifactPath is an artifact's address in the apps: /a/<id>.
func ArtifactPath(id string) string { return "/a/" + id }

// How long texts are. A lock screen shows about 40 letters of a title and 80
// of a body, an opened notification more. The push relay takes 512 bytes of
// each (relaypush.MaxTextBytes).
const (
	titleLetters      = 120
	bodyLetters       = 160
	lockScreenLetters = 80
	textBytes         = 512
)

// cut keeps a text to one line of at most limit letters, and ends a longer one
// after a whole word. A script without spaces, or one very long word, ends
// after a letter and its marks.
func cut(text string, limit int) string {
	text = kernel.CleanName(text)
	if utf8.RuneCountInString(text) <= limit && len(text) <= textBytes {
		return text
	}
	end := len(kernel.ClipBytes(kernel.ClipChars(text, limit-1), textBytes-len("…")))
	if space := strings.LastIndexByte(text[:end], ' '); text[end] != ' ' && space > end/2 {
		end = space
	}
	return strings.TrimRight(text[:end], " ,;:·—-") + "…"
}
