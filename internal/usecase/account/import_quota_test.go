package account_test

// Import must leave room for drafts, both incoming and already saved.

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func onePlace(t *testing.T) (*testkit.Env, kernel.OwnerID) {
	t.Helper()
	e := testkit.New(t)
	admin, _ := e.Public(t)
	bob, _ := e.Member(t, "bob@example.com", account.RoleMember)
	must(t, e.Accounts.SetQuota(ctx, admin, bob, account.QuotaInput{MaxArtifacts: 1}))
	return e, bob
}

func TestImportCountsNewDraftsButNotEdits(t *testing.T) {
	for _, edit := range []bool{false, true} {
		src := testkit.New(t)
		owner, _ := src.Owner(t)
		d, err := src.Library.SaveDraft(ctx, owner, library.DraftInput{Title: "First", Body: "words"})
		must(t, err)
		var id string
		if edit {
			pub, err := src.Library.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID})
			must(t, err)
			id = pub.ArtifactID
		}
		_, err = src.Library.SaveDraft(ctx, owner, library.DraftInput{ArtifactID: id, Title: "Second", Body: "more words"})
		must(t, err)
		var buf bytes.Buffer
		must(t, src.Accounts.Export(ctx, owner, &buf))
		dst, bob := onePlace(t)
		err = importInto(t, dst, bob, buf.Bytes())
		drafts, readErr := dst.Library.Drafts(ctx, bob)
		must(t, readErr)
		if edit {
			must(t, err)
			if len(drafts.Drafts) != 1 || drafts.Drafts[0].ArtifactID != id {
				t.Errorf("missing editing draft: %+v", drafts)
			}
		} else if !kernel.Is(err, kernel.KindForbidden) || len(drafts.Drafts) != 0 {
			t.Errorf("two new drafts: import %v, stored %d", err, len(drafts.Drafts))
		}
	}
}

func TestImportRespectsReservedDraft(t *testing.T) {
	e, bob := onePlace(t)
	d, err := e.Library.SaveDraft(ctx, bob, library.DraftInput{Title: "First", Body: "keep"})
	must(t, err)
	err = importInto(t, e, bob, exportWithFile(t))
	var refusal *kernel.Error
	if !errors.As(err, &refusal) || refusal.Kind != kernel.KindForbidden || !strings.Contains(refusal.Msg, "1 of 1") || !strings.Contains(refusal.Fix, "delete artifacts") {
		t.Errorf("import refusal: %v", err)
	}
	kept, err := e.Library.Draft(ctx, bob, d.ID)
	must(t, err)
	u, err := e.Accounts.Usage(ctx, bob)
	must(t, err)
	sha := fmt.Sprintf("%x", sha256.Sum256(bytes.Repeat([]byte{9}, 2<<20)))
	if _, found := e.Blobs.Get(sha); found || u.Bytes != 0 || u.Artifacts != 1 || kept.Body != "keep" {
		t.Errorf("after refusal: file present=%v usage=%+v draft=%+v", found, u, kept)
	}
}
