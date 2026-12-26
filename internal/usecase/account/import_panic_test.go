package account

import (
	"archive/zip"
	"context"
	"testing"
)

type brokenStorage struct{ Blobs }

func (brokenStorage) Stat(context.Context, string) (int64, bool, error) { panic("storage failed") }

func TestImportReturnsWorkerPanicToCaller(t *testing.T) {
	s := &Service{d: Deps{Blobs: brokenStorage{}}}
	defer func() {
		if got := recover(); got != "storage failed" {
			t.Fatalf("caller recovered %v", got)
		}
	}()
	_, _ = s.putFiles(t.Context(), map[string]*zip.File{"file": {}})
}
