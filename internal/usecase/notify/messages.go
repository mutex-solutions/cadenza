package notify

import (
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// What happened, as said after the agent's name. With private titles on the
// title is "<agent> <phrase> · <machine>" and nothing the agent wrote shows.
const (
	phraseQuestion = "asks a question"
	phraseWaiting  = "is waiting for your answer"
	phraseReview   = "wants your OK"
	phrasePosted   = "posted work to look at"
	phraseReady    = "has finished"
	phraseRequest  = "wants to read, edit or publish something of yours"
	phrasePublish  = "made a public page"
	phraseSynced   = "made a public page that keeps up to date"
)

// Bodies with private titles off, under the agent's own title. They never
// quote the agent: its words show only in the app.
const (
	bodyQuestion = "Has a question for you."
	bodyWaiting  = "Is waiting for your answer."
	bodyReview   = "Wants your OK."
	bodyPosted   = "Posted work to look at."
	bodyReady    = "Finished: ready for your review."
	bodyRequest  = "Wants to read, edit or publish an artifact. Open the request to answer."
	bodyPublish  = "Made a public page to this."
	bodySynced   = "Made a public page to this. It keeps up to date."
	bodyPrivate  = "Open Cadenza to see it."
	// bodyOpenRequest never offers to approve: the app does that.
	bodyOpenRequest = "Open the request to answer."
)

// note is a notification before the owner's settings shape it.
type note struct {
	kind   string
	info   library.EventInfo
	phrase string // after the agent's name, with private titles on
	body   string // with private titles off
	unless string // a kind whose own notification replaces this one when it is on
	came   bool   // somebody can open the owner's artifact now
}

// where is what a title names after the agent: your computer, or for somebody
// else's artifact its owner, whose computers are not yours to know.
func (n note) where() string {
	if n.info.Owner != "" {
		return n.info.SharedBy
	}
	return n.info.Machine
}

// questionNote is a question's notification: a review asks for your OK.
func questionNote(info library.EventInfo) note {
	switch {
	case info.Review:
		return note{kind: notifydomain.KindReview, info: info, phrase: phraseReview, body: bodyReview}
	case info.Waiting:
		return note{kind: notifydomain.KindQuestion, info: info, phrase: phraseWaiting, body: bodyWaiting}
	}
	if info.Questions > 1 {
		// Questions sent together notify once, and say how many they are.
		n := strconv.Itoa(info.Questions)
		return note{kind: notifydomain.KindQuestion, info: info, phrase: "asks " + n + " questions", body: "Has " + n + " questions for you."}
	}
	return note{kind: notifydomain.KindQuestion, info: info, phrase: phraseQuestion, body: bodyQuestion}
}

// SharedPath is Shared with you in the apps: a shared copy is not an
// artifact, so its notification opens that screen.
const SharedPath = "/shared"

func (n note) message(private bool) Message {
	if n.kind == notifydomain.KindShared && n.info.Owner == "" && !n.came && n.info.Did == "" {
		return Message{Kind: n.kind, Title: sharedTitle(n.info, private), Body: bodyPrivate, URL: SharedPath, Titled: !private}
	}
	msg := Message{Kind: n.kind, ThreadID: n.info.ThreadID, shared: n.info.Owner != ""}
	if n.info.ThreadID != "" {
		msg.URL = ArtifactPath(n.info.ThreadID)
	}
	switch n.kind {
	case notifydomain.KindShared:
		msg.Title, msg.Body, msg.Titled = n.openedTitle(private), bodyPrivate, !private
		return msg
	case notifydomain.KindDevice:
		msg.Title, msg.Body, msg.URL = "New sign-in to your Cadenza account", "If this wasn't you, sign that device out in Settings.", "/settings"
		return msg
	case notifydomain.KindTakedown:
		msg.Title, msg.Body, msg.Titled = takedownTitle(n.info, private), bodyTakedown, !private
		return msg
	}
	if !private {
		msg.Title, msg.Body, msg.Titled = Title(n.info.Agent, n.where(), n.info.Title), n.body, true
		return msg
	}
	msg.Title, msg.Body = cut(n.info.Agent+" "+n.phrase+" · "+n.where()), bodyPrivate
	if n.kind == notifydomain.KindRequest {
		msg.Body = bodyOpenRequest
	}
	return msg
}

// bodyTakedown says where the way to answer is: the link itself.
const bodyTakedown = "Open the link to see why and to send a counter-notice."

// takedownTitle is "A public page of yours was taken down", naming the copy
// only when private titles are off.
func takedownTitle(info library.EventInfo, private bool) string {
	if private || info.Title == "" {
		return "A public page of yours was taken down"
	}
	return cut("Your public page to “" + info.Title + "” was taken down")
}

// sharedTitle is "Mai shared something with you", with the title only when
// private titles are off.
func sharedTitle(info library.EventInfo, private bool) string {
	if private || info.Title == "" {
		return cut(info.Agent + " shared something with you")
	}
	return cut(info.Agent + " shared “" + info.Title + "” with you")
}

// openedTitle is sharedTitle for an artifact itself, or for its owner "Khoa can
// open what you shared".
func (n note) openedTitle(private bool) string {
	if n.info.Mention != "" {
		return mentionTitle(n.info, private)
	}
	if did, ok := personDid[n.info.Did]; ok {
		if private || n.info.Title == "" {
			return cut(n.info.Agent + " " + did[1])
		}
		return cut(n.info.Agent + " " + strings.Replace(did[0], "%s", n.info.Title, 1))
	}
	if !n.came {
		return sharedTitle(library.EventInfo{Agent: n.info.SharedBy, Title: n.info.Title}, private)
	}
	if private || n.info.Title == "" {
		return cut(n.info.Agent + " can now open something you shared")
	}
	return cut(n.info.Agent + " can now open “" + n.info.Title + "”")
}

func mentionTitle(info library.EventInfo, private bool) string {
	what, who := "something", "someone"
	if !private {
		if info.Title != "" {
			what = "“" + info.Title + "”"
		}
		who = "@" + info.Handle
	}
	switch info.Mention {
	case library.MentionRef:
		return cut("Somebody mentioned you in " + what)
	case "asked":
		return cut(info.Agent + " wants to share " + what + " with " + who)
	default:
		return cut(info.Agent + " shared " + what + " with " + who)
	}
}

// ArtifactPath is an artifact's address in the apps: /a/<id>.
func ArtifactPath(id string) string { return "/a/" + id }

// Title is "<agent> · <machine> — <title>", e.g.
// "Claude Code · vm-03 — Checkout redesign: keep promo field visible?".
func Title(agent, machine, title string) string {
	t := agent + " · " + machine
	if title != "" {
		t += " — " + title
	}
	return cut(t)
}

// cut keeps a title to 120 characters.
func cut(t string) string {
	if r := []rune(t); len(r) > 120 {
		return string(r[:119]) + "…"
	}
	return t
}
