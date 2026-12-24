package files

import (
	"context"
	"errors"
	"testing"
)

func TestDropUnusedRechecksHoldersAndContinuesPastRefusedDelete(t *testing.T) {
	ctx := context.Background()
	const refused, reused, unused = "refused", "reused", "unused"
	repo := &memRepo{}
	refusal := errors.New("store refused the delete")
	blobs := &deleteHookBlobs{
		fakeBlobs: &fakeBlobs{objects: map[string]int64{refused: 1, reused: 1, unused: 1}},
		onDelete: func(ctx context.Context, sha string) error {
			if sha != refused {
				return nil
			}
			return errors.Join(repo.SaveFile(ctx, &Record{Owner: "another-account", SHA256: reused, Size: 1}), refusal)
		},
	}
	if err := NewDropper(repo, blobs).DropUnused(ctx, []string{refused, reused, unused}); !errors.Is(err, refusal) {
		t.Fatalf("DropUnused returned %v; want the refusal", err)
	}
	if _, ok := blobs.objects[reused]; !ok {
		t.Error("a file adopted after marking was deleted")
	}
	if _, ok := blobs.objects[unused]; ok {
		t.Error("a refused deletion blocked the next unused file")
	}
}

type deleteHookBlobs struct {
	*fakeBlobs
	onDelete func(context.Context, string) error
}

func (b *deleteHookBlobs) Delete(ctx context.Context, sha string) error {
	if err := b.onDelete(ctx, sha); err != nil {
		return err
	}
	return b.fakeBlobs.Delete(ctx, sha)
}
