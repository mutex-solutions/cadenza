package storetest

// JSON may spell a hash in more ways than one. Whatever reads as a use of a
// file keeps it, and gives nobody access to it.

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// spellings are ways to write a file reference that decode to the same file,
// and text that names it and doesn't decode.
func spellings(ref media.FileRef) map[string]string {
	plain, escaped := jsonText(ref), `\u00`+hexOf(ref.SHA256[0])+ref.SHA256[1:]
	var all strings.Builder
	for i := range len(ref.SHA256) {
		all.WriteString(`\u00` + hexOf(ref.SHA256[i]))
	}
	return map[string]string{
		"first digit escaped": strings.Replace(plain, ref.SHA256, escaped, 1),
		"all digits escaped":  strings.Replace(plain, ref.SHA256, all.String(), 1),
		"key escaped":         strings.Replace(plain, `"sha256"`, `"\u0073ha\u00325\u0036"`, 1),
		"key in capitals":     strings.Replace(plain, `"sha256"`, `"SHA256"`, 1),
		"not JSON":            plain + `}`,
	}
}

func hexOf(c byte) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[c>>4], digits[c&15]})
}

// escapedSheet adds an artifact whose filled template has value as its shot.
func (w *fileWorld) escapedSheet(t *testing.T, id, value string) {
	t.Helper()
	rows := sheetExport(picture("unused"))
	delete(rows, "files")
	rows["threads"][0]["id"], rows["posts"][0]["thread_id"] = id, id
	rows["posts"][0]["id"], rows["posts"][0]["retry_id"], rows["attachments"][0]["post_id"] = "p_"+id, "retry_"+id, "p_"+id
	rows["attachments"][0]["data"] = `{"shot":{"file":` + value + `}}`
	must(t, w.s.Archive().ImportRows(ctx, owner, nil, tablesOf(rows)))
}

func testPurgeKeepsEscaped(t *testing.T, s Store) {
	w := newFileWorld(s)
	kept := map[string]media.FileRef{}
	add := func(why string, use func(ref media.FileRef)) {
		ref := w.stored(t, why)
		id, _ := w.artifact(t, ref)
		must(t, w.lib.Delete(ctx, owner, id))
		kept[why] = ref
		use(ref)
	}
	n := 0
	for how := range spellings(picture("any")) {
		add("version, "+how, func(ref media.FileRef) {
			n++
			w.escapedSheet(t, "t_escaped"+strconv.Itoa(n), spellings(ref)[how])
		})
	}
	add("draft", func(ref media.FileRef) {
		must(t, s.Archive().ImportRows(ctx, owner, nil, tablesOf(map[string][]account.Row{"drafts": {{"id": "d_1", "owner_id": "o_x", "artifact_id": "",
			"title": "Draft", "body": "", "files": "[" + spellings(ref)["all digits escaped"] + "]", "created_at": 1, "updated_at": 1}}})))
	})
	add("held copy", func(ref media.FileRef) {
		svc := sharing.NewService(sharing.Deps{Store: s.Sharing(), Files: w.files, Renderer: plainText{}, Clock: w.clock,
			Publisher: eventlog.NewBus(0), Accounts: publicMode{}})
		view := `{"template":"sheet","version":1,"slots":[{"name":"shot","block":"image","value":{"file":` + spellings(ref)["all digits escaped"] + `}}]}`
		_, err := svc.Receive(ctx, &sharingdomain.HostKey{ID: "hk_1", Owner: owner}, sharing.IncomingCopy{Audience: sharingdomain.AudiencePublic,
			Content: sharing.CopyContent{Title: "copy", Version: 1,
				Post: library.PostView{Attachments: []library.AttachmentView{{Template: "sheet", Data: json.RawMessage(view)}}}}})
		must(t, err)
	})
	gone := w.stored(t, "no use left")
	id, _ := w.artifact(t, gone)
	must(t, w.lib.Delete(ctx, owner, id))

	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, len(kept)+1)
	w.wantGone(t, gone)
	for why, ref := range kept {
		if !w.recorded(t, ref) {
			t.Errorf("%s: the file is gone", why)
		}
		threads, err := s.Library().FileThreads(ctx, owner, ref.SHA256, "", 10)
		must(t, err)
		if len(threads) != 0 {
			t.Errorf("%s: whoever reads %s may download the file", why, threads[0].ID)
		}
	}
}
