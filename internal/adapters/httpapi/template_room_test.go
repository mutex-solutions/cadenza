package httpapi_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Templates and blocks count for the account's room. One that is over it
// because of them keeps, reads, uses and removes them and stores files as
// before: only a new version waits for room.
func TestTemplatesCountForTheAccountsRoom(t *testing.T) {
	w := newTogetherAt(t)
	key, actor := w.Session(t, w.machineOf(t, w.mai, "desk"), "s-1")
	guide := strings.Repeat("Say what changed. ", 200)
	card := map[string]any{"name": "card", "guide": guide, "fields": []any{map[string]string{"name": "day", "type": "text"}}, "html": "<b>{{day}}</b>", "sample": map[string]string{"day": "Monday"}}
	page := func(useFor string) map[string]any {
		return map[string]any{"definition": map[string]any{"name": "week", "use_for": useFor, "guide": guide,
			"slots": []any{map[string]any{"name": "main", "block": "card", "required": true}}, "example": map[string]any{"main": map[string]string{"day": "Monday"}}}}
	}
	usage := func() account.Usage {
		u, err := w.Store.Account().Usage(ctx, w.mai)
		w.must(t, err)
		return u
	}
	before := usage().Bytes
	w.mustCall(t, "POST", "/api/v1/templates", w.maiToken, map[string]any{"definition": card}, nil)
	w.mustCall(t, "POST", "/api/v1/templates", key, page("A week"), nil)
	stored := usage().Bytes - before
	if stored < 2*int64(len(guide)) {
		t.Fatalf("a template and a block of over %d bytes each count as %d", len(guide), stored)
	}
	w.must(t, w.Accounts.SetQuota(ctx, w.ana, w.mai, account.QuotaInput{MaxBytes: before + 2000}))

	for path, token := range map[string]string{"/api/v1/templates": w.maiToken, "/api/v1/catalog": key} {
		body := page("Another week")
		if path == "/api/v1/catalog" {
			raw, _ := json.Marshal(body["definition"])
			body, token = map[string]any{"text": string(raw)}, w.maiToken
		}
		code, e := w.call(t, "POST", path, token, body, nil)
		if code != 403 || !strings.HasPrefix(e.Message, "this would exceed the storage limit: ") || e.Fix != "delete artifacts you no longer need. Deleted artifacts count for 7 more days" {
			t.Errorf("%s over the room: %d %+v", path, code, e)
		}
	}
	card["name"] = "new-card"
	if code, _ := w.call(t, "POST", "/api/v1/templates", w.maiToken, map[string]any{"definition": card}, nil); code != 403 {
		t.Errorf("a first version over the room: %d", code)
	}

	w.mustCall(t, "POST", "/api/v1/templates", key, page("A week"), nil) // the same again adds nothing
	var info spec.TemplateInfo
	w.mustCall(t, "GET", "/api/v1/templates/week", key, nil, &info)
	if info.Version != 1 {
		t.Errorf("version %d in use", info.Version)
	}
	w.mustCall(t, "POST", "/api/v1/posts", key, spec.ShowInput{RetryID: "week-1", Title: "This week",
		Attachments: []spec.Attachment{{Template: "week", Version: 1, Data: json.RawMessage(`{"main":{"day":"Friday"}}`)}}}, nil)
	w.UploadAs(t, actor, "a.png", media.TypePNG, []byte(strings.Repeat("a", 500)))
	w.mustCall(t, "DELETE", "/api/v1/catalog/template/week", w.maiToken, nil, nil)
	w.mustCall(t, "POST", "/api/v1/catalog/template/week/restore", w.maiToken, nil, nil)

	w.must(t, w.Accounts.SetQuota(ctx, w.ana, w.mai, account.QuotaInput{MaxBytes: 1 << 20}))
	w.mustCall(t, "POST", "/api/v1/templates", key, page("Another week"), nil)
}

// The usage page and the list for admins show what the storage limit holds
// files to: with templates stored too, a file goes in exactly when the page
// has room for it.
func TestUsageShowsTheRoomFilesHave(t *testing.T) {
	w := newTogetherAt(t)
	shown := func() int64 {
		t.Helper()
		var u spec.Usage
		w.mustCall(t, "GET", "/api/v1/account/usage", w.maiToken, nil, &u)
		var all spec.AccountList
		w.mustCall(t, "GET", "/api/v1/accounts", w.anaToken, nil, &all)
		for _, a := range all.Accounts {
			if a.ID == string(w.mai) && a.Usage.Bytes != u.Bytes {
				t.Errorf("mai sees %d bytes, admins see %d", u.Bytes, a.Usage.Bytes)
			}
		}
		return u.Bytes
	}
	add := func(size int64) error {
		data := []byte(strings.Repeat("a", int(size)))
		sum := sha256.Sum256(data)
		ref := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: size, Type: media.TypeOctetStream, Name: "a.bin"}
		if _, err := w.Files.PrepareUpload(ctx, w.mai, []media.FileRef{ref}); err != nil {
			return err
		}
		w.Blobs.Put(ref.SHA256, data)
		_, err := w.Library.Upload(ctx, w.mai, library.UploadArtifactInput{Title: "A", Files: []media.FileRef{ref}})
		return err
	}
	w.mustCall(t, "POST", "/api/v1/templates", w.maiToken, map[string]any{"definition": map[string]any{"name": "card", "guide": strings.Repeat("Say what changed. ", 200),
		"fields": []any{map[string]string{"name": "day", "type": "text"}}, "html": "<b>{{day}}</b>", "sample": map[string]string{"day": "Monday"}}}, nil)
	const limit = 3000 // less than the template takes
	w.must(t, w.Accounts.SetQuota(ctx, w.ana, w.mai, account.QuotaInput{MaxBytes: limit}))
	w.must(t, add(1000))
	room := limit - shown()
	if room != 2000 {
		t.Errorf("after a file of 1,000 bytes the page has room for %d, want 2,000", room)
	}
	if err := add(2001); !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), ": 1 of 2.9 KB used") {
		t.Errorf("a file of a byte more than the room: %v", err)
	}
	w.must(t, add(2000))
	if got := shown(); got != limit {
		t.Errorf("full, the page shows %d of %d", got, limit)
	}
}
