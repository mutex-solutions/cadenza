package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// pressesOn are the three ways a person shares through a host, each with the
// id its press has, so that trying again after a lost answer finds it.
func pressesOn(f *fixture, home *sharing.Service, host string) map[string]func() (sharing.SentCopy, error) {
	return map[string]func() (sharing.SentCopy, error){
		"publish": func() (sharing.SentCopy, error) {
			return home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host, SendID: "press-0001"})
		},
		"send": func() (sharing.SentCopy, error) {
			return home.Send(ctx, f.ana, f.artifact, sharing.SendInput{HostID: host, To: "@bao", SendID: "press-0001"})
		},
		"copy link": func() (sharing.SentCopy, error) {
			return home.CopyLink(ctx, f.ana, f.artifact, sharing.CopyLinkInput{HostID: host, SendID: "press-0001"})
		},
	}
}

// A press whose answer was lost settles over the connection it was made for:
// the key can't change before, and the same press after makes nothing.
func TestAPressTriedAgainStaysWithItsHostKey(t *testing.T) {
	for _, press := range []string{"publish", "send", "copy link"} {
		t.Run(press, func(t *testing.T) {
			f, home, w, host := twoServers(t)
			again := pressesOn(f, home, host.ID)[press]
			w.lose = 1
			_, err := again()
			wantKind(t, err, kernel.KindUnavailable, "a lost answer")
			key, err := f.Sharing.AddHostKey(ctx, f.ana, "Another")
			must(t, err)
			_, err = home.SetHost(ctx, f.ana, host.ID, sharing.ShareHostSettings{Key: &key.Key})
			wantKind(t, err, kernel.KindConflict, "another key while a copy is not confirmed")
			made, err := again()
			must(t, err)

			f.anotherKey(t, home, host.ID)
			asked := len(w.sentIDs)
			late, err := again()
			if press == "send" { // the copy it made already, not another one
				must(t, err)
				if late.ID != made.ID {
					t.Fatalf("tried again: %+v, want the copy %s", late, made.ID)
				}
			} else {
				wantKind(t, err, kernel.KindNotFound, "the same press after the key changed")
			}
			if len(w.sentIDs) != asked {
				t.Fatal("it went out over the connection that took the place")
			}
		})
	}
}

// The key changes while files are on their way: nothing is made over the new
// connection. A host that keeps no ids still gets it over the one before.
func TestASendOnItsWayStopsWhenTheHostKeyChanges(t *testing.T) {
	for _, press := range []string{"publish", "send", "agent"} {
		for name, old := range map[string]bool{"": false, " at an older host": true} {
			t.Run(press+name, func(t *testing.T) {
				f, home, w, host := twoServers(t)
				w.old = old
				key, err := f.Sharing.AddHostKey(ctx, f.ana, "Before")
				must(t, err)
				host, err = home.SetHost(ctx, f.ana, host.ID, sharing.ShareHostSettings{Key: &key.Key})
				must(t, err)
				send := pressesOn(f, home, host.ID)[press]
				if press == "agent" {
					send = func() (sharing.SentCopy, error) {
						_, err := home.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: "Team"})
						return sharing.SentCopy{}, err
					}
				}
				var now sharing.ShareHost
				w.beforeAnswer = func() {
					w.beforeAnswer = nil
					now = f.anotherKey(t, home, host.ID)
				}
				_, err = send()
				if old {
					must(t, err)
					if len(w.keys) != 1 || w.keys[0] != key.Key || len(onHost(t, f, home, now.ID)) != 1 {
						t.Fatalf("sent %d times, or not over the connection it was chosen for", len(w.keys))
					}
					return
				}
				wantKind(t, err, kernel.KindConflict, "a send while the key changed")
				if len(w.sentIDs) != 0 || len(copiesOf(t, home, f)) != 0 {
					t.Fatalf("it went out: %v", w.sentIDs)
				}
			})
		}
	}
}

// Another key can't change a copy made before: the host takes neither an
// update by hand nor an automatic one for it, nor anything else about it.
func TestCopiesFromBeforeTakeNoUpdateOverAnotherHostKey(t *testing.T) {
	f, home, w, host := twoServers(t)
	page, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID, Sync: true})
	must(t, err)
	f.anotherKey(t, home, host.ID)
	f.publish(t, f.artifact)

	_, err = home.UpdateCopy(ctx, f.ana, page.ID)
	wantKind(t, err, kernel.KindNotFound, "an update by hand")
	_, err = home.SetPage(ctx, f.ana, page.ID, sharing.CopySetInput{On: new(false)})
	wantKind(t, err, kernel.KindNotFound, "switching the page off")
	_, err = home.TellPage(ctx, f.ana, page.ID, sharing.PageTellInput{To: "@bao"})
	wantKind(t, err, kernel.KindNotFound, "telling a person about the page")
	n, err := home.SyncDue(ctx)
	must(t, err)
	if n != 0 || w.pushes != 2 {
		t.Fatalf("%d updated, %d asked; want 0 and 2", n, w.pushes)
	}
	list := copiesOf(t, home, f)
	if len(list) != 1 || list[0].Version != 1 || list[0].State == sharingdomain.CopyUnconfirmed {
		t.Fatalf("listed: %+v, want the page at version 1", list)
	}
	if len(w.sentIDs) != 1 || !f.pageUp(page.Link) {
		t.Fatal("the page changed")
	}
}

// An agent that asks again for what was allowed before gets the copy that is
// there, and nothing new goes out.
func TestAskingAgainAfterAnotherHostKeyFindsTheCopy(t *testing.T) {
	f, home, w, host := twoServers(t)
	page := sharing.AgentShareInput{To: "Team"}
	id := f.asked(t, home, host.ID, page)
	made, err := home.DecidePublish(ctx, f.ana, id, allowFirst)
	must(t, err)
	f.anotherKey(t, home, host.ID)
	again, err := home.AgentShare(ctx, f.agent, f.artifact, page)
	must(t, err)
	if again.Link != made.Link || len(w.sentIDs) != 1 {
		t.Fatalf("asked again: %+v after %d sends, want %s", again, len(w.sentIDs), made.Link)
	}
	wantKind(t, home.UndoPublishDecision(ctx, f.ana, id), kernel.KindConflict, "undo of a yes")
}
