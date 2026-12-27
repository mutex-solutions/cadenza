package storetest

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func testFiles(t *testing.T, s Store) {
	f := s.Files()
	sha := "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	_, err := f.GetFile(ctx, owner, sha)
	wantNotFound(t, err)
	must(t, f.SaveFile(ctx, &files.Record{Owner: owner, SHA256: sha, Size: 3, Type: media.TypePDF, Name: "a.pdf", CreatedAt: t0}))
	must(t, f.SaveFile(ctx, &files.Record{Owner: owner, SHA256: sha, Size: 99, Type: media.TypePDF, Name: "b.pdf", CreatedAt: t0}))
	got, err := f.GetFile(ctx, owner, sha)
	must(t, err)
	if got.Size != 3 || got.Name != "a.pdf" {
		t.Fatalf("SaveFile must keep the first record: %+v", got)
	}
	must(t, f.MarkDeletion(ctx, sha))
	records, err := f.CopyRecords(ctx, owner, []string{sha, sha, "absent"})
	must(t, err)
	if len(records) != 1 || records[sha].Record != *got || !records[sha].Pending {
		t.Fatalf("copy records: %+v", records)
	}
	other, err := f.CopyRecords(ctx, "another", []string{sha})
	must(t, err)
	if len(other) != 0 {
		t.Fatal("read another owner's record")
	}
	must(t, f.ClearDeletion(ctx, sha))
	fresh := strings.Repeat("e", 64)
	for _, x := range []struct {
		sha  string
		want bool
	}{{sha, false}, {fresh, true}, {fresh, false}} {
		must(t, s.Library().InTx(ctx, func(r library.Repo) error {
			added, err := r.AddFile(ctx, &files.Record{Owner: owner, SHA256: x.sha, Size: 3, Type: media.TypePDF, Name: "a.pdf", CreatedAt: t0})
			if added != x.want {
				t.Errorf("AddFile of %s says %v", x.sha, added)
			}
			return err
		}))
	}
}
