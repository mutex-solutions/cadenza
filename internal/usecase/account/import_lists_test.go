package account_test

import (
	"bytes"
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The lists in a moved filled template and in the files beside it are counted
// before they are made.
func TestImportCountsListsBeforeTheyAreMade(t *testing.T) {
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	_, actor := src.Session(t, src.Machine(t, "vm0"), "s1")
	_, err := src.Library.Show(ctx, actor, library.ShowInput{Title: "Review", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: template.LayoutName, Data: json.RawMessage(template.LayoutExample)}}})
	must(t, err)
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))
	long := "[" + strings.Repeat("{},", 200_000) + "{}]"
	for column, value := range map[string]string{
		"view": `{"template":"@pages","version":1,"slots":[{"name":"start_1","block":"list","label":"L","value":` + long + `}]}`,
		"data": `{"$pages":` + long + `}`,
		"file": `{"drawing":{"box":[` + strings.Repeat("0,", 400_000) + `0]}}`,
	} {
		t.Run(column, func(t *testing.T) {
			dst := testkit.New(t)
			dest, _ := dst.Owner(t)
			export := editJSONL(t, buf.Bytes(), "attachments", func(r map[string]any) { r[column] = value })
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			err := importInto(t, dst, dest, export)
			runtime.ReadMemStats(&after)
			if used := (after.TotalAlloc - before.TotalAlloc) >> 20; !kernel.Is(err, kernel.KindInvalid) || used > 30 {
				t.Errorf("%d MB: %v", used, err)
			}
		})
	}
}
