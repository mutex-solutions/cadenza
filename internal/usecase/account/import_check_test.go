package account_test

import (
	"bytes"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

// exportWithSettings exports an account that chose Own work and a 30-day
// retention, so its export carries one row of each setting.
func exportWithSettings(t *testing.T) []byte {
	t.Helper()
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	_, err := src.Permission.SetLevel(ctx, owner, 1)
	must(t, err)
	_, err = src.Library.SetRetention(ctx, owner, 30)
	must(t, err)
	must(t, src.Files.SetKeepSharp(ctx, owner, true))
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))
	return buf.Bytes()
}

// importTarget is an account whose settings differ from the export's, so a
// refused import is seen to leave them alone.
func importTarget(t *testing.T) (*testkit.Env, kernel.OwnerID) {
	t.Helper()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	_, err := e.Permission.SetLevel(ctx, owner, 3)
	must(t, err)
	_, err = e.Library.SetRetention(ctx, owner, 90)
	must(t, err)
	return e, owner
}

func wantSettingsKept(t *testing.T, e *testkit.Env, owner kernel.OwnerID) {
	t.Helper()
	lvl, err := e.Permission.Settings(ctx, owner)
	must(t, err)
	ret, err := e.Library.Retention(ctx, owner)
	must(t, err)
	sharp, err := e.Files.KeepSharp(ctx, owner)
	must(t, err)
	if lvl.Level != 3 || ret.ArchivedDays != 90 || sharp {
		t.Fatalf("a refused import changed the settings: level %d, retention %d, sharp %v", lvl.Level, ret.ArchivedDays, sharp)
	}
}

func TestImportSetsTheExportsSettings(t *testing.T) {
	e, owner := importTarget(t)
	file := exportWithSettings(t)
	_, err := e.Accounts.Import(ctx, owner, owner, bytes.NewReader(file), int64(len(file)))
	must(t, err)
	lvl, _ := e.Permission.Settings(ctx, owner)
	ret, _ := e.Library.Retention(ctx, owner)
	sharp, _ := e.Files.KeepSharp(ctx, owner)
	if lvl.Level != 1 || ret.ArchivedDays != 30 || !sharp {
		t.Fatalf("imported settings: level %d, retention %d, sharp %v", lvl.Level, ret.ArchivedDays, sharp)
	}
}

// A session that changed between choosing the file and confirming (another
// tab signed in as someone else) must not import into the new account.
func TestImportRefusesAnotherAccountThanExpected(t *testing.T) {
	e, owner := importTarget(t)
	file := exportWithSettings(t)
	_, err := e.Accounts.Import(ctx, owner, "o_someone_else", bytes.NewReader(file), int64(len(file)))
	wantKind(t, err, kernel.KindConflict, "an import meant for another account")
	wantSettingsKept(t, e, owner)
	if u, _ := e.Accounts.Usage(ctx, owner); u.Artifacts != 0 {
		t.Fatalf("a refused import added %d artifacts", u.Artifacts)
	}
}

// An export missing its access-level row would reset the level to the
// broader default; its manifest still counts the row, so it is refused.
func TestImportRefusesCountsTheManifestDoesNotMatch(t *testing.T) {
	file := exportWithSettings(t)
	dropped := rewrite(t, file, func(name string, b []byte) []byte {
		if name == "tables/access_levels.jsonl" {
			return nil
		}
		return b
	})
	e, owner := importTarget(t)
	wantKind(t, importInto(t, e, owner, dropped), kernel.KindInvalid, "a missing access_levels row")
	wantSettingsKept(t, e, owner)

	extra := withEntry(t, file, "files/"+string(bytes.Repeat([]byte("a"), 64)), []byte("unlisted"))
	wantKind(t, importInto(t, e, owner, extra), kernel.KindInvalid, "a file the manifest does not count")
	wantSettingsKept(t, e, owner)
}

// Imported settings follow the rules a settings change does: no one-day
// retention, no access level that doesn't exist.
func TestImportRefusesSettingsASettingsChangeWould(t *testing.T) {
	file := exportWithSettings(t)
	e, owner := importTarget(t)
	oneDay := editJSONL(t, file, "retention_settings", func(r map[string]any) { r["archived_days"] = 1 })
	wantKind(t, importInto(t, e, owner, oneDay), kernel.KindInvalid, "a one-day retention")
	noLevel := editJSONL(t, file, "access_levels", func(r map[string]any) { r["level"] = 9 })
	wantKind(t, importInto(t, e, owner, noLevel), kernel.KindInvalid, "access level 9")
	halfSharp := editJSONL(t, file, "picture_settings", func(r map[string]any) { r["sharp"] = 2 })
	wantKind(t, importInto(t, e, owner, halfSharp), kernel.KindInvalid, "a picture choice that doesn't exist")
	notNumber := editJSONL(t, file, "access_levels", func(r map[string]any) { r["level"] = "1" })
	wantKind(t, importInto(t, e, owner, notNumber), kernel.KindInvalid, "a level that is not a number")
	wantSettingsKept(t, e, owner)
}
