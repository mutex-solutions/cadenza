package files

import (
	"fmt"
	"testing"
)

// An import holds LockFiles while it writes its files to storage, which takes
// minutes for many. Another account's upload of an unrelated file must not
// wait for it.
func TestAnImportsFileLocksLeaveUnrelatedUploadsFree(t *testing.T) {
	d := NewDropper(&memRepo{}, nil)
	imported := make([]string, 300)
	for i := range imported {
		imported[i] = fmt.Sprintf("imported-%d", i)
	}
	unlock := d.LockFiles(imported)
	defer unlock()
	held := 0
	for i := range d.locks.stripes {
		if d.locks.stripes[i].TryLock() {
			d.locks.stripes[i].Unlock()
		} else {
			held++
		}
	}
	const unrelated = "a file of another account"
	m := &d.locks.stripes[d.locks.stripe(unrelated)]
	if !m.TryLock() {
		t.Fatalf("an import of %d files holds %d of %d lock stripes: the upload of an unrelated file waits until the import has stored all of them",
			len(imported), held, shaStripeCount)
	}
	m.Unlock()
}

func TestOverlappingImportsKeepBytesUntilBothEnd(t *testing.T) {
	repo, blobs := droppable("same")
	d := NewDropper(repo, blobs)
	release := d.LockFiles([]string{"same"})
	stripe := &d.locks.stripes[d.locks.stripe("same")]
	if !stripe.TryLock() {
		release()
		t.Fatal("the import blocks a sweep instead of letting it mark the file for later")
	}
	stripe.Unlock()
	finish := d.LockFiles([]string{"same"})
	for _, end := range []func(){release, finish} {
		if err := d.DropUnused(t.Context(), []string{"same"}); err != nil {
			t.Fatal(err)
		}
		if len(blobs.objects) != 1 || !repo.pending["same"] {
			t.Fatal("a running import lost its file or the deletion mark")
		}
		end()
	}
	if err := d.DropUnused(t.Context(), []string{"same"}); err != nil {
		t.Fatal(err)
	}
	if len(blobs.objects) != 0 {
		t.Fatal("a finished import kept the unused file")
	}
}
