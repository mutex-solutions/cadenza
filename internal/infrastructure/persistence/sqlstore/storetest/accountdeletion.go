package storetest

// Changes that meet the deletion of their account. They need an engine with
// more than one writer.

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// deletion is the deletion of the account member makes.
var deletion = account.Deletion{Owner: owner, Email: "ana@example.com", Role: account.RoleMember, Actor: owner}

// heldFiles runs then once, when a transaction over sharing first holds files.
type heldFiles struct {
	sharing.Store
	then func()
}

func (h *heldFiles) InTx(c context.Context, fn func(sharing.Repo) error) error {
	return h.Store.InTx(c, func(r sharing.Repo) error { return fn(heldFilesRepo{r, h}) })
}

type heldFilesRepo struct {
	sharing.Repo
	h *heldFiles
}

func (r heldFilesRepo) KeepFiles(c context.Context, o kernel.OwnerID, shas []string) ([]string, error) {
	missing, err := r.Repo.KeepFiles(c, o, shas)
	if then := r.h.then; then != nil && err == nil {
		r.h.then = nil
		then()
	}
	return missing, err
}

// SendDuringAccountDeletion checks that sending a copy and the deletion of the
// sender's account don't wait for each other. remove runs the deletion once,
// so that a deadlock shows; wait returns once it waits.
func SendDuringAccountDeletion(t *testing.T, s Store, remove func(context.Context, account.Deletion) error, wait func()) {
	w := &sentWorld{fileWorld: newFileWorld(s)}
	w.member(t)
	w.pic = w.stored(t, "sent")
	id, _ := w.fileWorld.artifact(t, w.pic)
	for who, handle := range map[kernel.OwnerID]string{owner: "sender", peer: "peer"} {
		must(t, s.Sharing().SaveProfile(ctx, sharingdomain.Profile{Owner: who, Handle: handle, WhoCanSend: sharingdomain.SendersApprove}))
	}
	limited, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	deleted := make(chan error, 1)
	held := &heldFiles{Store: s.Sharing(), then: func() {
		go func() { deleted <- remove(limited, deletion) }()
		wait()
	}}
	_, err := w.sharing(held).Send(limited, owner, id, sharing.SendInput{To: "@peer"})
	if held.then != nil {
		t.Fatalf("the send never held the file: %v", err)
	}
	// The account may be gone by the time the send's answer is put together.
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("the send: %v", err)
	}
	if err := <-deleted; err != nil {
		t.Errorf("the deletion: %v", err)
	}
	if w.recorded(t, w.pic) {
		t.Error("the account's file is still on record")
	}
}

// ReceiveDuringAccountDeletion is the same for a copy another server sends
// with the account's key, whose sender's kept handle goes live with it: both
// take the lock of all handles after the files.
func ReceiveDuringAccountDeletion(t *testing.T, s Store, remove func(context.Context, account.Deletion) error, wait func()) {
	w := &sentWorld{fileWorld: newFileWorld(s)}
	w.member(t)
	pic := w.stored(t, "sent")
	kept := sharingdomain.Profile{Owner: owner, Kept: "sender", WhoCanSend: sharingdomain.SendersApprove}
	must(t, s.Sharing().SaveProfile(ctx, kept))
	must(t, s.Sharing().SaveProfile(ctx, sharingdomain.Profile{Owner: peer, Handle: "peer", WhoCanSend: sharingdomain.SendersApprove}))
	limited, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	deleted := make(chan error, 1)
	held := &heldFiles{Store: s.Sharing(), then: func() {
		go func() { deleted <- remove(limited, deletion) }()
		wait()
	}}
	_, err := w.sharing(held).Receive(limited, &sharingdomain.HostKey{ID: "hk_1", Owner: owner}, sharing.IncomingCopy{
		Audience: sharingdomain.AudiencePerson, To: "@peer", As: "sender",
		Content: sharing.CopyContent{Title: "Plan", Kind: "post", Version: 1, Post: library.PostView{Attachments: []library.AttachmentView{{File: &pic}}}}})
	if held.then != nil {
		t.Fatalf("the copy never held the file: %v", err)
	}
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("the copy: %v", err)
	}
	if err := <-deleted; err != nil {
		t.Errorf("the deletion: %v", err)
	}
	// It went live before the deletion read it, so it is held.
	old, err := s.Sharing().OldHandlesLike(ctx, "sender")
	must(t, err)
	if len(old) != 1 || old[0].Handle != "" {
		t.Errorf("held after the deletion: %+v", old)
	}
}

// FileDuringAccountDeletion checks that a file added while its account is being
// deleted goes with it, bytes included. pause keeps the deletion waiting at the
// account's versions until resume; wait returns once it waits.
func FileDuringAccountDeletion(t *testing.T, s Store, pause func() (resume func()), wait func()) {
	w := newFileWorld(s)
	w.member(t)
	w.artifact(t, w.stored(t, "before"))
	resume := pause()
	deleted := make(chan error, 1)
	go func() {
		_, err := s.Archive().DeleteAccount(ctx, deletion)
		deleted <- err
	}()
	wait()
	late := w.stored(t, "late")
	resume()
	must(t, <-deleted)
	w.sweep(t, 0)
	w.wantGone(t, late)
}
