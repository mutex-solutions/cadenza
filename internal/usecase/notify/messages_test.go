package notify

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestSharedWithYouShowsTheTitleOnlyWhenNotPrivate(t *testing.T) {
	n := note{kind: notifydomain.KindShared, info: library.EventInfo{ThreadID: "c_1", Agent: "Mai", Title: "Onboarding flow"}}
	if m := n.message(true); m.Title != "Mai shared something with you" || m.URL != SharedPath || m.ThreadID != "" {
		t.Fatalf("private: %+v", m)
	}
	if m := n.message(false); m.Title != "Mai shared “Onboarding flow” with you" || m.URL != SharedPath || m.ThreadID != "" {
		t.Fatalf("not private: %+v", m)
	}
}

func TestPublishAndRequestMessages(t *testing.T) {
	info := library.EventInfo{ThreadID: "t_2", Agent: "Codex", Machine: "build-1", Title: "Release notes"}
	pub := note{kind: notifydomain.KindPublish, info: info, phrase: phrasePublish, body: bodyPublish}
	if m := pub.message(true); m.Title != "Codex made a public link · build-1" || m.Body != bodyPrivate {
		t.Fatalf("publish, private: %+v", m)
	}
	if m := pub.message(false); m.Title != "Codex · build-1 — Release notes" || m.Body != bodyPublish {
		t.Fatalf("publish: %+v", m)
	}
	req := note{kind: notifydomain.KindRequest, info: info, phrase: phraseRequest, body: bodyRequest}
	if m := req.message(false); m.Body != "Wants to read, edit or publish an artifact. Open the request to answer." {
		t.Fatalf("a request to edit comes as this kind too: %+v", m)
	}
	for _, private := range []bool{true, false} {
		if m := req.message(private); m.Body == "" || m.URL != "/a/t_2" {
			t.Fatalf("a request opens the artifact and never approves: %+v", m)
		}
	}
}

func TestNewSignInOpensSettings(t *testing.T) {
	if m := (note{kind: notifydomain.KindDevice}).message(true); m.URL != "/settings" || m.Kind != notifydomain.KindDevice {
		t.Fatalf("%+v", m)
	}
}

func TestSummaryMessageCounts(t *testing.T) {
	if m := summaryMessage(1); m.Body != "1 notification is waiting in Cadenza." || m.Kind != notifydomain.KindSummary {
		t.Fatalf("%+v", m)
	}
	if m := summaryMessage(3); m.Body != "3 notifications are waiting in Cadenza." {
		t.Fatalf("%+v", m)
	}
}

// A takedown opens the artifact its link came from and names it only when
// private titles are off.
func TestTakedownNamesTheLinkOnlyWhenNotPrivate(t *testing.T) {
	n := note{kind: notifydomain.KindTakedown, info: library.EventInfo{ThreadID: "t_3", Title: "Onboarding flow"}}
	if m := n.message(true); m.Title != "A public link of yours was taken down" || m.URL != "/a/t_3" || m.Body != bodyTakedown || m.Titled {
		t.Fatalf("private: %+v", m)
	}
	if m := n.message(false); m.Title != "Your public link to “Onboarding flow” was taken down" || m.URL != "/a/t_3" || !m.Titled {
		t.Fatalf("not private: %+v", m)
	}
	away := note{kind: notifydomain.KindTakedown, info: library.EventInfo{Title: "Onboarding flow"}}
	if m := away.message(false); m.URL != "" || m.ThreadID != "" {
		t.Fatalf("a link whose artifact is on another source opens the app only: %+v", m)
	}
}
