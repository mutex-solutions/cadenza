package account_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

func val(v string, t int64, by string) account.SyncedValue {
	return account.SyncedValue{V: json.RawMessage(`"` + v + `"`), T: t, By: by}
}

// Two clients sync appearance: each key keeps its newest value, an older
// write never wins, and owners never see each other's settings.
func TestSyncedSettingsKeepTheNewestValuePerKey(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	ana, _ := e.Person(t, "ana")
	bao, _ := e.Person(t, "bao")

	doc, err := e.Accounts.MergeSynced(ctx, ana, "appearance", account.SyncedDoc{"theme": val("dark", 10, "phone"), "font": val("geist", 10, "phone")})
	must(t, err)
	if len(doc) != 2 {
		t.Fatalf("first write: %+v", doc)
	}
	doc, err = e.Accounts.MergeSynced(ctx, ana, "appearance", account.SyncedDoc{"theme": val("light", 5, "laptop"), "font": val("mono", 20, "laptop")})
	must(t, err)
	if string(doc["theme"].V) != `"dark"` || string(doc["font"].V) != `"mono"` || doc["font"].By != "laptop" {
		t.Fatalf("merge: %+v", doc)
	}
	other, err := e.Accounts.Synced(ctx, bao, "appearance")
	must(t, err)
	if len(other) != 0 {
		t.Fatalf("bao sees ana's settings: %+v", other)
	}
	_, err = e.Accounts.MergeSynced(ctx, ana, "passwords", account.SyncedDoc{})
	wantKind(t, err, kernel.KindInvalid, "an unknown category")

	must(t, e.Accounts.ClearSynced(ctx, ana))
	doc, err = e.Accounts.Synced(ctx, ana, "appearance")
	must(t, err)
	if len(doc) != 0 {
		t.Fatalf("after clearing: %+v", doc)
	}
}

// A removed source is a tombstone like any other value: a phone that still
// lists the source with an older stamp cannot bring it back, and a later add
// wins over the removal.
func TestSyncedSourceRemovalsStick(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	ana, _ := e.Person(t, "ana")
	live := json.RawMessage(`{"url":"https://acme.example","name":"Acme"}`)
	gone := json.RawMessage(`{"removed":true}`)

	_, err := e.Accounts.MergeSynced(ctx, ana, "sources", account.SyncedDoc{"acme.example": {V: live, T: 10, By: "phone"}})
	must(t, err)
	_, err = e.Accounts.MergeSynced(ctx, ana, "sources", account.SyncedDoc{"acme.example": {V: gone, T: 20, By: "laptop"}})
	must(t, err)
	doc, err := e.Accounts.MergeSynced(ctx, ana, "sources", account.SyncedDoc{"acme.example": {V: live, T: 10, By: "tablet"}})
	must(t, err)
	if string(doc["acme.example"].V) != string(gone) {
		t.Fatalf("an older listing brought the source back: %+v", doc)
	}
	doc, err = e.Accounts.MergeSynced(ctx, ana, "sources", account.SyncedDoc{"acme.example": {V: live, T: 30, By: "tablet"}})
	must(t, err)
	if string(doc["acme.example"].V) != string(live) {
		t.Fatalf("adding it again after the removal: %+v", doc)
	}
}

// Notification choices sync as separate keys, and a stamp far in the future
// is pulled back to now so a broken clock cannot win forever.
func TestSyncedNotificationsAndFutureStamps(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	ana, _ := e.Person(t, "ana")
	now := e.Clock.Now().UnixMilli()
	far := now + 10*24*3600*1000

	doc, err := e.Accounts.MergeSynced(ctx, ana, "notifications", account.SyncedDoc{
		"question": {V: json.RawMessage(`true`), T: far, By: "phone"},
		"publish":  {V: json.RawMessage(`false`), T: now + 1000, By: "phone"},
	})
	must(t, err)
	if doc["question"].T != now || doc["publish"].T != now+1000 {
		t.Fatalf("stamps: %+v", doc)
	}
	doc, err = e.Accounts.MergeSynced(ctx, ana, "notifications", account.SyncedDoc{"question": {V: json.RawMessage(`false`), T: now + 1, By: "laptop"}})
	must(t, err)
	if string(doc["question"].V) != "false" || string(doc["publish"].V) != "false" {
		t.Fatalf("a later change lost to the clamped one: %+v", doc)
	}
}

// How new notes start follows the person to their other devices.
func TestSyncedNotesChoices(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	ana, _ := e.Person(t, "ana")
	_, err := e.Accounts.MergeSynced(ctx, ana, "notes", account.SyncedDoc{"notes_start": val("owner", 10, "phone")})
	must(t, err)
	doc, err := e.Accounts.Synced(ctx, ana, "notes")
	must(t, err)
	if string(doc["notes_start"].V) != `"owner"` {
		t.Fatalf("notes choices: %+v", doc)
	}
}

// readSettings counts the documents that are read, which happens while other
// accounts wait.
type readSettings struct {
	account.Settings
	reads int
}

func (r *readSettings) GetSetting(c context.Context, key string) (string, error) {
	r.reads++
	return r.Settings.GetSetting(c, key)
}

// What can't fit is refused before anybody waits for it; what fits after the
// merge is taken, however much of what was sent is old.
func TestSyncedSettingsAreMeasuredFirst(t *testing.T) {
	e := testkit.New(t)
	_, _ = e.Public(t)
	ana, _ := e.Person(t, "ana")
	settings := &readSettings{Settings: e.Store.Settings()}
	svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: settings, Clock: e.Clock})
	many := account.SyncedDoc{}
	for i := range 20_000 {
		many[fmt.Sprintf("k%d", i)] = val("", 1, "")
	}
	_, err := svc.MergeSynced(ctx, ana, "appearance", many)
	wantKind(t, err, kernel.KindInvalid, "20,000 settings")
	if settings.reads != 0 {
		t.Errorf("refused after %d reads", settings.reads)
	}
	large := strings.Repeat("x", 40<<10)
	_, err = svc.MergeSynced(ctx, ana, "appearance", account.SyncedDoc{"a": val(large, 5, ""), "b": val(large, 5, "")})
	wantKind(t, err, kernel.KindInvalid, "80 KB")
	_, err = svc.MergeSynced(ctx, ana, "appearance", account.SyncedDoc{"a": val("a", 9, ""), "b": val("b", 9, "")})
	must(t, err)
	doc, err := svc.MergeSynced(ctx, ana, "appearance", account.SyncedDoc{"a": val(large, 5, ""), "b": val(large, 5, ""), "c": val("c", 5, "")})
	must(t, err)
	if len(doc) != 3 || string(doc["a"].V) != `"a"` {
		t.Errorf("merged %d settings, a is %.20s", len(doc), doc["a"].V)
	}
}
