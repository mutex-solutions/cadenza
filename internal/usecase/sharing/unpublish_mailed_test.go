package sharing_test

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// leaves takes who out of Ana's artifact.
func (f *fixture) leaves(t *testing.T, who kernel.OwnerID) {
	t.Helper()
	x, err := f.Library.Resolve(ctx, library.Caller{Account: who}, f.artifact, librarydomain.RoleView)
	must(t, err)
	must(t, f.Sharing.Leave(ctx, x))
}

// The link of an emailed invitation lets nobody back in after Unpublish, whether
// they left before it or after. Undo opens it again, Publish again alone doesn't.
func TestUnpublishClosesTheLinkOfAnInvitationThatWasUsed(t *testing.T) {
	for name, before := range map[string]bool{"left before": true, "left after": false} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			f.canvas(t)
			id := f.gives(t, "bao@example.com", librarydomain.RoleView).LinkID
			token := tokenIn(t, f.lastMail(t))
			f.accept(t, f.bao, token)
			if before {
				f.leaves(t, f.bao)
			}
			out, err := f.Sharing.Unpublish(ctx, f.ana, f.artifact, false)
			must(t, err)
			if !slices.Equal(out.ClosedLinks, []string{id}) {
				t.Errorf("wrong links to undo: %v, want %s", out.ClosedLinks, id)
			}
			if !before {
				// Who is in keeps the artifact, and the email still leads there.
				f.wantRole(t, "after Unpublish", f.bao, librarydomain.RoleView)
				f.accept(t, f.bao, token)
				if look, err := f.Sharing.LookInvite(ctx, "", token); err != nil || look.From.Handle != "ana" {
					t.Errorf("the invitation of somebody who is in: %+v %v", look, err)
				}
				f.leaves(t, f.bao)
			}
			f.refused(t, "after Unpublish", f.bao, token, kernel.KindNotFound, kernel.ReasonOff)
			// The owner has no switch for it, so it isn't counted as one to turn on.
			off, err := f.Sharing.Republish(ctx, f.ana, f.artifact, nil)
			must(t, err)
			if off != (sharing.StillOff{}) {
				t.Errorf("after Publish again: %+v", off)
			}
			f.refused(t, "after Publish again", f.bao, token, kernel.KindNotFound, kernel.ReasonOff)
			_, err = f.Sharing.Republish(ctx, f.ana, f.artifact, out.ClosedLinks)
			must(t, err)
			f.accept(t, f.bao, token)
		})
	}
}

// An invitation nobody answered yet is a person in the owner's list: it stays,
// as one by @name does.
func TestUnpublishKeepsAnInvitationThatWaits(t *testing.T) {
	f := setup(t)
	f.canvas(t)
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	token := tokenIn(t, f.lastMail(t))
	out, err := f.Sharing.Unpublish(ctx, f.ana, f.artifact, false)
	must(t, err)
	if len(out.ClosedLinks) != 0 {
		t.Errorf("an invitation that waits was closed: %v", out.ClosedLinks)
	}
	f.accept(t, f.bao, token)
}
