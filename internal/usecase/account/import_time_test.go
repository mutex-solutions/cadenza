package account

import (
	"archive/zip"
	"context"
	"testing"
	"testing/synctest"
	"time"
)

type importClock struct {
	BlobSweeper
	deadline time.Time
}

func (*importClock) LockFiles([]string) func() { return func() {} }
func (c *importClock) Settled(ctx context.Context, _ ...string) error {
	c.deadline, _ = ctx.Deadline()
	return context.Canceled
}
func TestImportAllowsTimeForBytesAndFiles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		clock := &importClock{}
		s := &Service{d: Deps{Sweeper: clock}}
		blobs := map[string]*zip.File{"a": {}, "b": {}}
		for _, f := range blobs {
			f.UncompressedSize64 = 1 << 19
		}
		_, _ = s.storeImport(t.Context(), "owner", nil, blobs)
		if got := time.Until(clock.deadline); got != 5*time.Minute+time.Second+20*time.Millisecond {
			t.Errorf("allowed %v", got)
		}
		if importWrites != 16 {
			t.Errorf("writers %d", importWrites)
		}
	})
}
func TestImportKeepsAttachmentsFromExportOnly(t *testing.T) {
	reply := Row{"artifacts": `["here","gone"]`}
	tables := []Table{{Name: "threads", Rows: []Row{{"id": "here"}}}, {Name: "replies", Rows: []Row{reply}}}
	if err := checkAttached(tables); err != nil || reply["artifacts"] != `["here"]` {
		t.Fatalf("attachments %v: %v", reply, err)
	}
}
