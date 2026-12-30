package storetest

import (
	"encoding/json"
	"fmt"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// mover is the account the round trip imports into.
const mover = kernel.OwnerID("o_moved")

func fileRecord(hash string, size int64) *files.Record {
	return &files.Record{Owner: owner, SHA256: hash, Size: size, Type: media.TypePNG, Name: "shot.png", CreatedAt: t0}
}

func ownerRecord(id string) *accessdomain.Owner {
	return &accessdomain.Owner{ID: kernel.OwnerID(id), PasswordHash: "x", CreatedAt: t0}
}

// fillAccount gives owner something in every table an export carries, and
// returns the id of the thread carrying its post, reply and file.
func fillAccount(t *testing.T, s Store) string {
	t.Helper()
	haveAccount(s, owner)
	buildLibraryFixture(t, s)
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "with a file", t0)
	must(t, r.CreateThread(ctx, th))
	must(t, r.CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: th.ID, Seq: 1, Title: "t", SessionID: sID,
		RetryID: "r1", CreatedAt: t0, Files: []string{sha('f')}}))
	repID := kernel.NewID("r")
	must(t, r.CreateReply(ctx, &library.Reply{ID: repID, Owner: owner, ThreadID: th.ID, SessionID: sID,
		Kind: librarydomain.ReplyNote, Text: "nice", CreatedAt: t0}))
	must(t, r.CreateAnswerReceipt(ctx, &library.AnswerReceipt{Owner: owner, SendID: "send-0001", ThreadID: th.ID, Fingerprint: "f",
		Result: `[{"reply":"` + repID + `"}]`, CreatedAt: t0}))
	replyGrant, err := permissiondomain.NewGrant(permissiondomain.GrantSpec{Owner: owner, ArtifactID: th.ID,
		Scope: permissiondomain.ScopeMachine, SubjectID: mID, Origin: permissiondomain.OriginReply, ReplyID: repID}, t0)
	must(t, err)
	must(t, s.Permission().CreateGrant(ctx, replyGrant))
	// Another session the owner lets edit, and the version it added.
	_, editor := seedOn(t, s, mID)
	canEdit, err := permissiondomain.NewGrant(permissiondomain.GrantSpec{Owner: owner, ArtifactID: th.ID,
		Scope: permissiondomain.ScopeSession, SubjectID: editor, Origin: permissiondomain.OriginDirect, CanEdit: true}, t0)
	must(t, err)
	must(t, s.Permission().CreateGrant(ctx, canEdit))
	must(t, r.CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: th.ID, Seq: 2, Title: "t", SessionID: editor,
		RetryID: "r2", CreatedAt: t0, BaseSeq: 1, ByGrant: true, ByAgent: "codex", ByMachine: "macbook"}))
	must(t, s.Files().SaveFile(ctx, fileRecord(sha('f'), 42)))
	must(t, s.Permission().SetLevel(ctx, owner, permissiondomain.LevelOwnWork, t0))
	must(t, s.Catalog().Change(ctx, owner, func(w catalogdomain.Writer) error {
		if err := w.CreateBlock(ctx, &catalogdomain.Stored{Owner: owner, Name: "card", Version: 1, Source: "pasted", Definition: []byte(`{"name":"card","fields":[],"html":"Hi","sample":{}}`), CreatedAt: t0}); err != nil {
			return err
		}
		return w.PutHead(ctx, owner, catalogdomain.Head{Kind: "block", Name: "card", Use: 1, Created: t0.UnixMilli()})
	}))
	must(t, s.Catalog().CreateTemplate(ctx, &catalogdomain.Stored{Owner: owner, Name: "mine", Version: 1, Source: "custom",
		Definition: []byte(`{"name":"mine"}`), CreatedAt: t0, Blocks: map[string]int{"card": 1}}))
	must(t, r.CreateDraft(ctx, &library.Draft{ID: kernel.NewID("d"), Owner: owner, Title: "plan", Body: "draft",
		CreatedAt: t0, UpdatedAt: t0}))
	must(t, r.SetRetention(ctx, owner, 30, t0))
	must(t, s.Files().SetKeepSharp(ctx, owner, true, t0))
	must(t, r.SetAgentsArchiveOthers(ctx, owner, true, t0))
	must(t, r.SaveAgentArchive(ctx, owner, th.ID, library.AgentArchive{Agent: "codex", At: t0, Was: librarydomain.ThreadReady}))
	must(t, r.SeeAgentArchive(ctx, owner, library.SeenArchive{ID: th.ID, ArchivedAt: t0}, t0.Add(time.Hour)))
	must(t, s.Settings().SetSetting(ctx, "file_origin:"+string(owner)+":"+th.ID, fileOrigin))
	return th.ID
}

const fileOrigin = `{"sender":"Alex Le"}`

// export reads every row an account has, by table.
func export(t *testing.T, s Store, who kernel.OwnerID) map[string][]account.Row {
	t.Helper()
	out := map[string][]account.Row{}
	must(t, s.Archive().Export(ctx, who, func(table string, r account.Row) error {
		out[table] = append(out[table], r)
		return nil
	}, func(account.Row) error { return nil }))
	return out
}

func tablesOf(rows map[string][]account.Row) []account.Table {
	var out []account.Table
	for name, rs := range rows {
		// Through JSON, as an export file carries them.
		b, _ := json.Marshal(rs)
		dec := json.NewDecoder(strings.NewReader(string(b)))
		dec.UseNumber()
		var back []account.Row
		if err := dec.Decode(&back); err != nil {
			panic(err)
		}
		out = append(out, account.Table{Name: name, Rows: back})
	}
	return out
}

// RoundTrip exports an account from one store, imports it into another
// under a new account, and checks every row of every table came across:
// the export carries everything between engines too.
func RoundTrip(t *testing.T, from, to Store) {
	fillAccount(t, from)
	newContent(t, from, owner, "Weekly").version("", `{}`)
	before := export(t, from, owner)
	for _, tb := range sqlstore.ArchiveTables {
		if tb.Name != "attachments" && len(before[tb.Name]) == 0 {
			t.Errorf("the fixture has no %s rows, so the round trip doesn't check them", tb.Name)
		}
	}
	must(t, to.Archive().ImportRows(ctx, mover, nil, tablesOf(before)))
	after := export(t, to, mover)
	for _, tb := range sqlstore.ArchiveTables {
		want, got := canonical(before[tb.Name], tb), canonical(after[tb.Name], tb)
		if strings.Join(want, "\n") != strings.Join(got, "\n") {
			t.Errorf("%s after the round trip:\n got %v\nwant %v", tb.Name, got, want)
		}
	}
	wantEditing(t, after)
	wantCatalogUses(t, to, mover, "notes", 9, "Weekly")
	if mine := after["templates"][0]; mine["source"] != "custom" || mine["blocks"] != `{"card":1}` {
		t.Errorf("the template after the round trip: source %v, blocks %v", mine["source"], mine["blocks"])
	}
	origins := after[account.OriginsTable]
	if len(origins) != 1 || origins[0]["origin"] != fileOrigin {
		t.Fatalf("where the artifact came from, after the round trip: %v", origins)
	}
	kept, err := to.Settings().GetSetting(ctx, "file_origin:"+string(mover)+":"+origins[0]["artifact_id"].(string))
	if err != nil || kept != fileOrigin {
		t.Fatalf("the origin is kept as %q, %v", kept, err)
	}
	m, err := to.Access().GetMachine(ctx, mover, after["machines"][0]["id"].(string))
	must(t, err)
	if !m.Removed() {
		t.Error("an imported machine must arrive removed: CLIs pair again")
	}
}

// RoundTripAfterDelete checks that an export made while a recently deleted
// artifact's rows are still waiting for the purge leaves out every row tied
// to its gone thread, so it imports cleanly on another server.
func RoundTripAfterDelete(t *testing.T, from, to Store) {
	thID := fillAccount(t, from)
	th, err := from.Library().GetThread(ctx, owner, thID)
	must(t, err)
	replies, err := from.Library().ListReplies(ctx, owner, thID)
	must(t, err)
	if len(replies) == 0 {
		t.Fatal("the fixture has no reply to link a grant to")
	}
	mID, sID := seed(t, from)
	other := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "other", t0)
	must(t, from.Library().CreateThread(ctx, other))
	linked, err := permissiondomain.NewGrant(permissiondomain.GrantSpec{Owner: owner, ArtifactID: other.ID,
		Scope: permissiondomain.ScopeMachine, SubjectID: mID, Origin: permissiondomain.OriginReply, ReplyID: replies[0].ID}, t0)
	must(t, err)
	must(t, from.Permission().CreateGrant(ctx, linked))
	_, err = from.Library().EndArtifactAccess(ctx, owner, thID)
	must(t, err)
	must(t, from.Library().RemoveStars(ctx, thID))
	must(t, from.Library().RemoveArtifact(ctx, th, t0))
	before := export(t, from, owner)
	for _, p := range before["posts"] {
		if id, _ := p["thread_id"].(string); id == thID {
			t.Fatal("the export kept a post of a deleted thread")
		}
	}
	for _, rg := range before["reply_grants"] {
		if id, _ := rg["reply_id"].(string); id == replies[0].ID {
			t.Fatal("the export kept a reply grant linked to a deleted thread")
		}
	}
	for _, g := range before["grants"] {
		if id, _ := g["reply_id"].(string); id == replies[0].ID {
			t.Fatal("the export kept a grant pointing at a deleted thread's reply")
		}
	}
	must(t, to.Archive().ImportRows(ctx, mover, nil, tablesOf(before)))
	after := export(t, to, mover)
	for _, tb := range sqlstore.ArchiveTables {
		want, got := canonical(before[tb.Name], tb), canonical(after[tb.Name], tb)
		if strings.Join(want, "\n") != strings.Join(got, "\n") {
			t.Errorf("%s after importing an export made after a delete:\n got %v\nwant %v", tb.Name, got, want)
		}
	}
}

// canonical is rows as sorted JSON without what an import sets itself: the
// owner, and when a place was ended.
func canonical(rows []account.Row, tb sqlstore.ArchiveTable) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		c := account.Row{}
		for k, v := range r {
			if k == "owner_id" || (tb.Place != "" && k == tb.Place) {
				continue
			}
			if n, ok := v.(json.Number); ok {
				v, _ = n.Int64()
			}
			c[k] = v
		}
		b, _ := json.Marshal(c)
		out = append(out, string(b))
	}
	sort.Strings(out)
	return out
}

// An export can't be imported into the server it came from: its ids are
// taken, and nothing is written.
func testArchiveSameServer(t *testing.T, s Store) {
	fillAccount(t, s)
	rows := export(t, s, owner)
	err := s.Archive().ImportRows(ctx, mover, nil, tablesOf(rows))
	if !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("import into the same server: %v, want a conflict", err)
	}
	// Another account's ids and the importer's own get the same answer,
	// with no count: an import must not measure other accounts.
	again := s.Archive().ImportRows(ctx, owner, nil, tablesOf(rows))
	if again == nil || again.Error() != err.Error() || strings.ContainsAny(err.Error(), "0123456789") {
		t.Fatalf("answers differ or carry a count: %q and %v", err, again)
	}
	if got := export(t, s, mover); len(got) != 0 {
		t.Fatalf("a refused import wrote %d tables", len(got))
	}
	bad := []account.Table{{Name: "owners", Rows: []account.Row{{"id": "o_x"}}}}
	if err := s.Archive().ImportRows(ctx, mover, nil, bad); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a table an export never carries: %v", err)
	}
	odd := []account.Table{{Name: "stars", Rows: []account.Row{{"artifact_id": "t_x", "created_at": json.Number("1"), "secret": "x"}}}}
	if err := s.Archive().ImportRows(ctx, mover, nil, odd); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("an unknown column: %v", err)
	}
}

// archiveTests are the export and import cases Run adds to storeTests.
func archiveTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"ArchiveSharing":         testArchiveSharing,
		"ArchiveSharingBlockers": testArchiveSharingBlockers,
		"ArchiveLastPlace":       testImportLastPlace,
		"ArchiveAndUpload":       testImportAndUploadShareRoom,
		"ArchiveSameServer":      testArchiveSameServer,
		"ArchiveImportSettings":  testArchiveImportSetsSettings,
		"ArchiveImportOldAgents": testArchiveImportsFromBeforeAgentArchives,
		"ArchiveImportOldBlocks": testArchiveImportsTemplatesWithoutBlocks,
	}
}

// An import leaves the account with the export's settings: one the export
// doesn't carry (its source never changed it) goes back to the default,
// rather than keeping the importing account's.
func testArchiveImportSetsSettings(t *testing.T, s Store) {
	must(t, s.Permission().SetLevel(ctx, mover, permissiondomain.LevelEverything, t0))
	must(t, s.Permission().SetAgentsEdit(ctx, mover, permissiondomain.AgentsEditEachOther, t0))
	must(t, s.Library().SetRetention(ctx, mover, 90, t0))
	must(t, s.Files().SetKeepSharp(ctx, mover, true, t0))
	rows := export(t, s, owner) // an account that never changed its settings
	if len(rows["access_levels"]) != 0 || len(rows["retention_settings"]) != 0 || len(rows["picture_settings"]) != 0 {
		t.Fatalf("an untouched account exports settings rows: %v", rows)
	}
	must(t, s.Archive().ImportRows(ctx, mover, nil, tablesOf(rows)))
	level, err := s.Permission().GetLevel(ctx, mover)
	must(t, err)
	days, err := s.Library().GetRetention(ctx, mover)
	must(t, err)
	sharp, err := s.Files().KeepSharp(ctx, mover)
	must(t, err)
	_, edit, err := s.Permission().Choices(ctx, mover)
	must(t, err)
	if level != permissiondomain.DefaultLevel || days != 0 || sharp || edit != permissiondomain.AgentsEditOwn {
		t.Fatalf("after importing an export without settings: level %v, retention %d days, sharp %v, agents edit %q; want the defaults", level, days, sharp, edit)
	}
	// An export that carries them sets them.
	must(t, s.Permission().SetLevel(ctx, owner, permissiondomain.LevelOwnWork, t0))
	must(t, s.Permission().SetAgentsEdit(ctx, owner, permissiondomain.AgentsEditEachOther, t0))
	must(t, s.Library().SetRetention(ctx, owner, 30, t0))
	must(t, s.Files().SetKeepSharp(ctx, owner, true, t0))
	settings := export(t, s, owner)
	must(t, s.Archive().ImportRows(ctx, mover, nil, tablesOf(map[string][]account.Row{
		"access_levels": settings["access_levels"], "retention_settings": settings["retention_settings"],
		"picture_settings": settings["picture_settings"]})))
	level, _ = s.Permission().GetLevel(ctx, mover)
	days, _ = s.Library().GetRetention(ctx, mover)
	sharp, _ = s.Files().KeepSharp(ctx, mover)
	_, edit, _ = s.Permission().Choices(ctx, mover)
	if level != permissiondomain.LevelOwnWork || days != 30 || !sharp || edit != permissiondomain.AgentsEditEachOther {
		t.Fatalf("after importing an export with settings: level %v, retention %d days, sharp %v, agents edit %q", level, days, sharp, edit)
	}
}

// ArchiveCovers checks every table is either exported or listed as left out
// with a reason, so a new table can't be forgotten by export.
func ArchiveCovers(t *testing.T, tables []string) {
	t.Helper()
	known := map[string]bool{}
	for _, tb := range sqlstore.ArchiveTables {
		known[tb.Name] = true
	}
	for name, why := range sqlstore.NotArchived {
		if known[name] || why == "" {
			t.Errorf("%s is both exported and left out, or left out without a reason", name)
		}
		known[name] = true
	}
	for _, name := range tables {
		if !known[name] {
			t.Errorf("table %s is neither in sqlstore.ArchiveTables nor in NotArchived with a reason", name)
		}
	}
}

// wantEditing checks that an export carries who may edit and who made which
// version from which.
func wantEditing(t *testing.T, rows map[string][]account.Row) {
	t.Helper()
	editors, made := 0, 0
	for _, g := range rows["grants"] {
		if truthy(g["can_edit"]) {
			editors++
		}
	}
	for _, p := range rows["posts"] {
		if truthy(p["by_grant"]) && fmt.Sprint(p["base_seq"]) == "1" && p["by_agent"] == "codex" && p["by_machine"] == "macbook" {
			made++
		}
	}
	if editors != 1 || made != 1 {
		t.Errorf("after the round trip %d grants can edit and %d versions name their maker, want 1 and 1", editors, made)
	}
}

// truthy reads a boolean column, which SQLite gives as a number.
func truthy(v any) bool {
	s := fmt.Sprint(v)
	return s == "true" || s == "1"
}
