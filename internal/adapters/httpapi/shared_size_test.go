package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The library's rows wait for what others shared, so a long list of it goes
// compressed to a client that takes that, and says the same.
func TestALongSharedListIsCompressed(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	owner, _ := h.Public(t)
	_, actor := h.Session(t, h.Machine(t, "vm-03"), "s-1")
	h.Handle(t, owner, "ana")
	_, bao := h.Person(t, "bao")
	file := h.UploadAs(t, actor, "a.png", media.TypePNG, []byte("pixels"))
	const sent = 12
	for i := range sent {
		shown, err := h.Library.Show(t.Context(), actor, library.ShowInput{Title: fmt.Sprintf("Plan %d", i), Summary: "x", NewThread: true, RetryID: fmt.Sprintf("r%d", i),
			Attachments: []library.AttachmentInput{{File: &file}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := h.Sharing.Send(t.Context(), owner, shown.ThreadID, sharing.SendInput{To: "@bao"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, query := range []string{"", "?pages=true", "?pages=true&what=copy,page,original"} {
		wire, body := readBody(t, h.API, "/api/v1/shared"+query, bao, "br, gzip")
		plain, same := readBody(t, h.API, "/api/v1/shared"+query, bao, "gzip;q=0")
		var list spec.SharedList
		if err := json.Unmarshal(body, &list); err != nil || len(list.Items) != sent {
			t.Fatalf("shared%s: %d items, want %d (%v)", query, len(list.Items), sent, err)
		}
		if plain != len(same) || !bytes.Equal(body, same) {
			t.Errorf("shared%s: encoding changed content", query)
		}
		if wire*2 > plain {
			t.Errorf("shared%s: %d bytes sent for %d, want less than half", query, wire, plain)
		}
	}
}
