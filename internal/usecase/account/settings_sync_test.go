package account_test

import (
	"encoding/json"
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
