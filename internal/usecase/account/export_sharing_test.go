// Sharing records in an account export are for the reader, not the importing server.
package account_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestExportSharingIsReadOnly(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	e.Handle(t, owner, "ana")
	bao, _ := e.Person(t, "bao")
	chi, _ := e.Person(t, "chi")
	must(t, e.Sharing.Always(ctx, owner, string(bao), true))
	must(t, e.Sharing.Block(ctx, owner, string(chi), true))
	d, err := e.Library.SaveDraft(ctx, owner, library.DraftInput{Title: "Plan", Body: "First draft"})
	must(t, err)
	pub, err := e.Library.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	sent, err := e.Sharing.Send(ctx, owner, pub.ArtifactID, sharing.SendInput{To: "@bao"})
	must(t, err)
	var buf bytes.Buffer
	must(t, e.Accounts.Export(ctx, owner, &buf))
	file := buf.Bytes()
	rows := bytes.Split(bytes.TrimSpace(zipEntry(t, file, "sharing.jsonl")), []byte("\n"))
	want := []map[string]any{
		{"kind": "profile", "handle": "ana"},
		{"kind": "contact", "person_id": string(bao), "handle": "bao", "name": "bao"},
		{"kind": "block", "person_id": string(chi), "handle": "chi", "name": "chi"},
		{"kind": "sent", "id": sent.ID, "artifact_id": pub.ArtifactID, "audience": sent.Audience, "version": float64(sent.Version)},
	}
	if len(rows) != len(want) {
		t.Fatalf("sharing records: %q", rows)
	}
	for i, row := range rows {
		var got map[string]any
		must(t, json.Unmarshal(row, &got))
		if !reflect.DeepEqual(got, want[i]) {
			t.Fatalf("record %d: got %v, want %v", i, got, want[i])
		}
	}
	checkSharingFile(t, file)
	dst := testkit.New(t)
	other, _ := dst.Public(t)
	dst.Handle(t, other, "delta")
	must(t, importInto(t, dst, other, file))
	people, err := dst.Sharing.People(ctx, other)
	must(t, err)
	copies, err := dst.Sharing.Copies(ctx, other, "")
	must(t, err)
	if people.Handle != "delta" || len(people.Contacts)+len(people.Blocked)+len(copies.Copies) != 0 {
		t.Fatalf("import changed sharing: %+v %+v", people, copies)
	}
}

func checkSharingFile(t *testing.T, file []byte) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	must(t, err)
	for _, f := range zr.File {
		if f.Name == "sharing.jsonl" && f.Mode().Perm() != 0444 {
			t.Errorf("sharing file mode: %v", f.Mode())
		}
	}
	for _, name := range []string{"index.html", "manifest.json"} {
		text := zipEntry(t, file, name)
		if !bytes.Contains(text, []byte("sharing.jsonl")) || !bytes.Contains(text, []byte("not imported")) {
			t.Errorf("%s does not explain sharing.jsonl", name)
		}
	}
}
