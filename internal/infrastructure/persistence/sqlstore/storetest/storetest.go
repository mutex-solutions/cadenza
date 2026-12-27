package storetest

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Store is what both engines provide.
type Store interface {
	Access() access.Store
	Account() account.Store
	Archive() account.Archive
	Library() library.Store
	Permission() permission.Store
	Files() files.Repo
	Catalog() catalogdomain.Repo
	Notify() notifydomain.Repo
	Events() eventlogdomain.Reader
	Settings() sqlstore.Settings
	Legal() legal.Repo
	Sharing() sharing.Store
	SearchFill() *sqlstore.SearchFill
}

// Run runs every test against stores made by open. Each call to open must
// return an empty store.
func Run(t *testing.T, open func(t *testing.T) Store) {
	groups := []func() map[string]func(*testing.T, Store){
		storeTests, accountTests, jointEditTests, filePurgeTests, copyPurgeTests,
		fileLossTests, exportFileTests, askEndTests, agentArchiveTests,
		draftTests, fileKeepingTests, undeleteTests, editingTests,
		permissionTests, archiveTests, sharingTests, clientTests,
		unconfirmedSentTests, publicPageTests, copyLinkTests, signinTests, noteTests, handleTests, originalTests, originalListTests, giveTests, shareLinkTests, togetherTests, noteSaveTests,
	}
	for _, tests := range groups {
		for name, fn := range tests() {
			t.Run(name, func(t *testing.T) { fn(t, open(t)) })
		}
	}
	Search(t, open)
}

func storeTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"Access":                 testAccess,
		"Threads":                testThreads,
		"ThreadCounts":           testThreadCounts,
		"Posts":                  testPosts,
		"Questions":              testQuestions,
		"Replies":                testReplies,
		"Corrections":            testCorrections,
		"QuestionSets":           testQuestionSets,
		"Transactions":           testTransactions,
		"Events":                 testEvents,
		"MaxSeq":                 testMaxSeq,
		"EventOrder":             testEventOrder,
		"Files":                  testFiles,
		"UploadGrants":           testUploadGrants,
		"OwnerScopedWrites":      testOwnerScopedWrites,
		"Catalog":                testCatalog,
		"Notify":                 testNotify,
		"Settings":               testSettings,
		"AccountSettings":        testAccountSettings,
		"ArtifactFiles":          testArtifactFiles,
		"RevokedSessions":        testRevokedSessions,
		"SetupRace":              testSetupRace,
		"EmailCodes":             testEmailCodes,
		"ResetPasswordRace":      testResetPasswordRace,
		"MintSessionRace":        testMintSessionRace,
		"MintStale":              testMintStale,
		"PairClaimRace":          testPairClaimRace,
		"RemoveMachineRules":     testRemoveMachineClearsRules,
		"RequestRace":            testRequestRace,
		"SubjectLive":            testSubjectLive,
		"TouchKeepsEnds":         testTouchKeepsEnds,
		"DecideStale":            testDecideStale,
		"EndRaces":               testEndRaces,
		"DecideTwice":            testDecideTwice,
		"ThreadPages":            testThreadPages,
		"LibraryFilters":         testLibraryFilters,
		"LibraryDrawingCopy":     testLibraryDrawingCopy,
		"LibrarySharedShares":    testLibrarySharedShares,
		"HiddenShares":           testHiddenShares,
		"OneRowPerOriginal":      testOneRowPerOriginal,
		"LibraryTieOrder":        testLibraryTieOrder,
		"ReplyTieOrder":          testReplyTieOrder,
		"LibraryRows":            testLibraryRows,
		"LibrarySessionCounts":   testLibrarySessionCounts,
		"LibraryPagesStable":     testLibraryPagesStable,
		"Stars":                  testStars,
		"OwnerArtifacts":         testOwnerArtifacts,
		"Drafts":                 testDrafts,
		"DeletedArtifacts":       testDeletedArtifacts,
		"ReplyArtifacts":         testReplyArtifacts,
		"DeleteReplyGrants":      testDeleteReplyGrants,
		"ReplyGrantIndependence": testReplyGrantIndependence,
		"ReplyGrantLeavesDirect": testReplyGrantLeavesDirectGrant,
		"OwnerChangeRaces":       testOwnerChangeRaces,
		"LostUpdates":            testLostUpdates,
		"StatusChangesBetween":   testStatusChangesBetween,
		"ReplaceVsAnswer":        testReplaceVsAnswer,
		"AgentOwnerRaces":        testAgentOwnerRaces,
		"NothingOutlivesDelete":  testNothingOutlivesADelete,
		"DeleteRaces":            testDeleteRaces,
		"UploadDoubleSubmit":     testUploadDoubleSubmit,
		"PickUpTakeBack":         testPickUpAndTakeBack,
		"ReviewsAndReads":        testReviewsAndReads,
		"QuestionsAreNoVersions": testQuestionsAreNoVersions,
		"Devices":                testDevices,
		"NotifySettings":         testNotifySettings,
		"Reports":                testReports,
		"ReportList":             testReportList,
		"LongReport":             testLongReport,
		"Terms":                  testTerms,
		"Retention":              testRetention,
		"KeepSharp":              testKeepSharp,
	}
}

func accountTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"Accounts":      testAccounts,
		"InviteLinks":   testInviteLinks,
		"Invites":       testInvites,
		"ReportsAndLog": testReportsAndLog,
		"ReportReason":  testReportReason,
		"OwnersWithout": testOwnersWithoutAccount,
	}
}

func sharingTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"ShareHosts":           testShareHosts,
		"ChangedShares":        testChangedShares,
		"AgentLinks":           testAgentLinks,
		"Copies":               testCopies,
		"People":               testPeople,
		"ShareInvites":         testShareInvites,
		"ShareInviteClaimRace": testShareInviteClaimRace,
		"PublishRequests":      testPublishRequests,
	}
}

var (
	ctx = context.Background()
	t0  = time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)
)

const owner = kernel.OwnerID("o_1")

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// discarded is the error alone of a DiscardDraft.
func discarded(_ string, err error) error { return err }

func wantNotFound(t *testing.T, err error) {
	t.Helper()
	if !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

func seed(t *testing.T, s Store) (machineID, sessionID string) {
	t.Helper()
	m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: owner, Name: "vm-03", KeyHash: kernel.NewID("k"), CreatedAt: t0, LastSeenAt: t0}
	must(t, s.Access().CreateMachine(ctx, m))
	return seedOn(t, s, m.ID)
}

// seedOn creates an agent session on machine machineID and returns their ids.
func seedOn(t *testing.T, s Store, machineID string) (string, string) {
	t.Helper()
	as := &accessdomain.AgentSession{ID: kernel.NewID("s"), Owner: owner, MachineID: machineID, Agent: "claude-code", ExternalID: kernel.NewID("x"),
		KeyHash: kernel.NewID("k"), CreatedAt: t0, LastUsedAt: t0}
	must(t, s.Access().CreateAgentSession(ctx, as))
	return machineID, as.ID
}

func testThreads(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	_, err := r.LatestOpenThread(ctx, owner, sID)
	wantNotFound(t, err)
	a := library.Actor{Owner: owner, SessionID: sID, MachineID: mID}
	older := library.NewThread(a, "older", t0)
	newer := library.NewThread(a, "newer", t0.Add(time.Minute))
	must(t, r.CreateThread(ctx, older))
	must(t, r.CreateThread(ctx, newer))
	older.MarkRead(t0.Add(time.Hour))
	must(t, r.UpdateThread(ctx, older))
	if g, _ := r.GetThread(ctx, owner, older.ID); !g.ReadAt.Equal(t0.Add(time.Hour)) {
		t.Fatal("read_at lost")
	}
	got, err := r.LatestOpenThread(ctx, owner, sID)
	must(t, err)
	if got.ID != newer.ID {
		t.Fatal("LatestOpenThread must pick the most recently updated")
	}
	must(t, newer.SetStatus(librarydomain.ThreadArchived, t0.Add(2*time.Minute)))
	must(t, r.UpdateThread(ctx, newer))
	got, _ = r.LatestOpenThread(ctx, owner, sID)
	if got.ID != older.ID {
		t.Fatal("archived threads are not open")
	}
	open, err := r.ListThreads(ctx, owner, "", false, 10)
	must(t, err)
	all, err := r.ListThreads(ctx, owner, "", true, 10)
	must(t, err)
	onMachine, err := r.ListThreads(ctx, owner, mID, false, 10)
	must(t, err)
	none, err := r.ListThreads(ctx, owner, "m_other", false, 10)
	must(t, err)
	if len(open) != 1 || len(all) != 2 || len(onMachine) != 1 || len(none) != 0 {
		t.Fatalf("list sizes: open %d all %d machine %d other %d", len(open), len(all), len(onMachine), len(none))
	}
	if all[0].ID != newer.ID {
		t.Fatal("threads must be newest change first")
	}
	if open[0].MachineName != "vm-03" || open[0].Agent != "claude-code" {
		t.Fatalf("row joins: %+v", open[0])
	}
	row, err := r.GetThreadRow(ctx, owner, older.ID)
	must(t, err)
	if row.Posts != 0 || row.OpenQuestions != 0 || row.Title != "older" {
		t.Fatalf("row = %+v", row)
	}
	_, err = r.GetThread(ctx, "o_other", older.ID)
	wantNotFound(t, err)
}

func testPosts(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "x", t0)
	must(t, r.CreateThread(ctx, th))
	ref := &media.FileRef{SHA256: "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08", Size: 3, Type: media.TypeWebP, Name: "a.webp", Width: 40, Height: 30}
	p := &library.Post{ID: "p_1", Owner: owner, ThreadID: th.ID, Seq: 1, Title: "t", Summary: "s", SummaryHTML: "<p>s</p>",
		SessionID: sID, RetryID: "r1", CreatedAt: t0, Attachments: []library.Attachment{
			{Index: 0, Template: "ui-change", Version: 1, Data: json.RawMessage(`{"a":1}`), View: json.RawMessage(`{"v":1}`)},
			{Index: 1, File: ref},
		}}
	p.Lang = "vi"
	must(t, r.CreatePost(ctx, p))
	got, err := r.GetPostByRetry(ctx, owner, sID, "r1")
	must(t, err)
	checkPostRoundTrip(t, got, ref)
	p2 := &library.Post{ID: "p_2", Owner: owner, ThreadID: th.ID, Seq: 2, Title: "t2", SessionID: sID, RetryID: "r2", CreatedAt: t0,
		Attachments: []library.Attachment{{Index: 0, File: ref}}}
	must(t, r.CreatePost(ctx, p2))
	dup := *p2
	dup.ID, dup.Seq = "p_3", 3
	if err := r.CreatePost(ctx, &dup); err == nil {
		t.Fatal("same session and retry id must be rejected")
	}
	posts, err := r.ListPosts(ctx, owner, th.ID)
	must(t, err)
	if len(posts) != 2 || posts[1].Lang != "vi" || posts[0].Seq != 1 || len(posts[0].Attachments) != 2 || len(posts[1].Attachments) != 1 {
		t.Fatalf("ListPosts: %+v", posts)
	}
	row, _ := r.GetThreadRow(ctx, owner, th.ID)
	if row.Posts != 2 {
		t.Fatalf("post count %d", row.Posts)
	}
	_, err = r.GetPost(ctx, owner, "p_missing")
	wantNotFound(t, err)
}

func checkPostRoundTrip(t *testing.T, got *library.Post, ref *media.FileRef) {
	t.Helper()
	if got.Lang != "vi" {
		t.Fatal("post lost its language")
	}
	if got.ID != "p_1" || len(got.Attachments) != 2 || got.Attachments[0].Template != "ui-change" ||
		string(got.Attachments[0].View) != `{"v":1}` || got.Attachments[1].File == nil || *got.Attachments[1].File != *ref ||
		got.Attachments[0].File != nil || got.SummaryHTML != "<p>s</p>" {
		t.Fatalf("post round trip: %+v", got)
	}
}

func testQuestions(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "x", t0)
	must(t, r.CreateThread(ctx, th))
	q := &library.Question{ID: "q_1", Owner: owner, ThreadID: th.ID, SessionID: sID, Text: "keep?", TextHTML: "<p>keep?</p>",
		Choices: []string{"yes", "no"}, Waiting: true, NotifyTitle: "n", Status: librarydomain.QuestionOpen, RetryID: "r1", CreatedAt: t0}
	must(t, r.CreateQuestion(ctx, q))
	q2 := &library.Question{ID: "q_2", Owner: owner, ThreadID: th.ID, SessionID: sID, Text: "free", Status: librarydomain.QuestionOpen,
		RetryID: "r2", CreatedAt: t0.Add(time.Second)}
	must(t, r.CreateQuestion(ctx, q2))
	dup := *q
	dup.ID = "q_dup"
	if err := r.CreateQuestion(ctx, &dup); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("duplicate question retry id must be a conflict, got %v", err)
	}
	got, err := r.GetQuestionByRetry(ctx, owner, sID, "r1")
	must(t, err)
	if len(got.Choices) != 2 || !got.Waiting || got.NotifyTitle != "n" || got.ClosedAt != nil {
		t.Fatalf("question round trip: %+v", got)
	}
	must(t, got.ReplaceWith("q_2", t0))
	must(t, r.UpdateQuestion(ctx, got))
	got, _ = r.GetQuestion(ctx, owner, "q_1")
	if got.Status != librarydomain.QuestionReplaced || got.ReplacedBy != "q_2" || got.ClosedAt == nil {
		t.Fatalf("update lost: %+v", got)
	}
	notifyOpenQuestion(t, s, th.ID, q.ID, q2.ID)
	g2, _ := r.GetQuestion(ctx, owner, "q_2")
	if g2.Choices != nil {
		t.Fatal("no choices should read back as nil")
	}
	qs, err := r.ListQuestions(ctx, owner, th.ID)
	must(t, err)
	if len(qs) != 2 || qs[0].ID != "q_1" {
		t.Fatalf("ListQuestions: %+v", qs)
	}
	row, _ := r.GetThreadRow(ctx, owner, th.ID)
	if row.OpenQuestions != 1 {
		t.Fatalf("open questions %d", row.OpenQuestions)
	}
	must(t, g2.Dismiss(t0.Add(2*time.Second)))
	must(t, r.CloseQuestion(ctx, g2))
	again := *g2
	if err := r.CloseQuestion(ctx, &again); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("closing a closed question: %v", err)
	}
	if got, _ := r.GetQuestion(ctx, owner, "q_2"); got.Status != librarydomain.QuestionDismissed {
		t.Fatalf("question status %q", got.Status)
	}
	testOpenReviews(t, r, owner, th, sID, t0)
}

func testOpenReviews(t *testing.T, r library.Store, owner kernel.OwnerID, th *library.Thread, sID string, at time.Time) {
	t.Helper()
	for _, q := range []*library.Question{
		{ID: "q_review", Owner: owner, ThreadID: th.ID, SessionID: sID, Text: "ok?", Status: librarydomain.QuestionOpen,
			Review: true, RetryID: "r3", CreatedAt: at.Add(3 * time.Second)},
		{ID: "q_plain", Owner: owner, ThreadID: th.ID, SessionID: sID, Text: "plain?", Status: librarydomain.QuestionOpen,
			RetryID: "r4", CreatedAt: at.Add(4 * time.Second)},
	} {
		must(t, r.CreateQuestion(ctx, q))
	}
	reviews, err := r.ListOpenReviews(ctx, owner, th.ID)
	must(t, err)
	if len(reviews) != 1 || reviews[0].ID != "q_review" {
		t.Fatalf("open reviews: %+v", reviews)
	}
}

func testReplies(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "x", t0)
	must(t, r.CreateThread(ctx, th))
	files := []media.FileRef{{SHA256: "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08", Size: 3, Type: media.TypeWebP, Name: "photo.webp", Width: 40, Height: 30}}
	mk := func(id string, seq int64, kind string) *library.Reply {
		return &library.Reply{ID: id, Owner: owner, ThreadID: th.ID, SessionID: sID, Kind: kind, Seq: seq, CreatedAt: t0}
	}
	a := mk("r_1", 10, librarydomain.ReplyAnswer)
	a.QuestionID, a.Choice, a.Files = "q_1", "yes", files
	c := mk("r_2", 11, librarydomain.ReplyComment)
	c.Spot = &library.Spot{Attachment: 0, Line: 12, Quote: "x := 1"}
	c.Extra = json.RawMessage(`{"labels":["a"]}`)
	n := mk("r_3", 12, librarydomain.ReplyNote)
	for _, x := range []*library.Reply{a, c, n} {
		must(t, r.CreateReply(ctx, x))
	}
	notifyAfterAnswer(t, s, th.ID)
	got, err := r.AnswerFor(ctx, owner, "q_1")
	must(t, err)
	if got.ID != "r_1" || len(got.Files) != 1 || got.Files[0] != files[0] {
		t.Fatalf("AnswerFor: %+v", got)
	}
	gc, _ := r.GetReply(ctx, owner, "r_2")
	if gc.Spot == nil || gc.Spot.Line != 12 || string(gc.Extra) != `{"labels":["a"]}` || gc.Files != nil {
		t.Fatalf("comment round trip: %+v", gc)
	}
	und, err := r.Undelivered(ctx, owner, sID, 10, 10)
	must(t, err)
	if len(und) != 2 || und[0].ID != "r_2" {
		t.Fatalf("Undelivered after 10: %+v", und)
	}
	nMarked, err := r.MarkDelivered(ctx, owner, sID, 11, t0)
	must(t, err)
	if nMarked != 2 {
		t.Fatalf("MarkDelivered marked %d, want 2", nMarked)
	}
	und, _ = r.Undelivered(ctx, owner, sID, 0, 10)
	if len(und) != 1 || und[0].ID != "r_3" {
		t.Fatalf("Undelivered after marking: %+v", und)
	}
	must(t, r.SetAgentReply(ctx, owner, gc.ID, "fixed", t0.Add(time.Hour)))
	reps, err := r.ListReplies(ctx, owner, th.ID)
	must(t, err)
	if len(reps) != 3 || reps[1].AgentReply != "fixed" || reps[0].DeliveredAt == nil {
		t.Fatalf("ListReplies: %+v", reps)
	}
	cur, err := r.GetCursor(ctx, sID)
	must(t, err)
	if cur != 0 {
		t.Fatal("unset cursor must be 0")
	}
	must(t, r.SetCursor(ctx, sID, 11))
	must(t, r.SetCursor(ctx, sID, 12))
	if cur, _ = r.GetCursor(ctx, sID); cur != 12 {
		t.Fatalf("cursor = %d", cur)
	}
}

func testFiles(t *testing.T, s Store) {
	f := s.Files()
	sha := "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	_, err := f.GetFile(ctx, owner, sha)
	wantNotFound(t, err)
	must(t, f.SaveFile(ctx, &files.Record{Owner: owner, SHA256: sha, Size: 3, Type: media.TypePDF, Name: "a.pdf", CreatedAt: t0}))
	must(t, f.SaveFile(ctx, &files.Record{Owner: owner, SHA256: sha, Size: 99, Type: media.TypePDF, Name: "b.pdf", CreatedAt: t0}))
	got, err := f.GetFile(ctx, owner, sha)
	must(t, err)
	if got.Size != 3 || got.Name != "a.pdf" {
		t.Fatalf("SaveFile must keep the first record: %+v", got)
	}
	fresh := strings.Repeat("e", 64)
	for _, x := range []struct {
		sha  string
		want bool
	}{{sha, false}, {fresh, true}, {fresh, false}} {
		must(t, s.Library().InTx(ctx, func(r library.Repo) error {
			added, err := r.AddFile(ctx, &files.Record{Owner: owner, SHA256: x.sha, Size: 3, Type: media.TypePDF, Name: "a.pdf", CreatedAt: t0})
			if added != x.want {
				t.Errorf("AddFile of %s says %v", x.sha, added)
			}
			return err
		}))
	}
}

func testCatalog(t *testing.T, s Store) {
	c := s.Catalog()
	_, err := c.LatestTemplate(ctx, owner, "db-migration")
	wantNotFound(t, err)
	for v := 1; v <= 2; v++ {
		must(t, c.CreateTemplate(ctx, &catalogdomain.Stored{Owner: owner, Name: "db-migration", Version: v, Source: catalogdomain.SourceAgent,
			Definition: json.RawMessage(`{"v":` + string(rune('0'+v)) + `}`), CreatedAt: t0}))
	}
	must(t, c.CreateTemplate(ctx, &catalogdomain.Stored{Owner: owner, Name: "api-change", Version: 1, Source: catalogdomain.SourceOwner,
		Definition: json.RawMessage(`{}`), CreatedAt: t0}))
	if err := c.CreateTemplate(ctx, &catalogdomain.Stored{Owner: owner, Name: "api-change", Version: 1, Definition: json.RawMessage(`{}`), CreatedAt: t0}); err == nil {
		t.Fatal("versions are immutable: duplicate must fail")
	}
	latest, err := c.LatestTemplate(ctx, owner, "db-migration")
	must(t, err)
	v1, err := c.GetTemplate(ctx, owner, "db-migration", 1)
	must(t, err)
	if latest.Version != 2 || string(v1.Definition) != `{"v":1}` {
		t.Fatalf("latest %+v v1 %+v", latest, v1)
	}
	all, err := c.ListLatestTemplates(ctx, owner)
	must(t, err)
	if len(all) != 2 || all[0].Name != "api-change" || all[1].Version != 2 {
		t.Fatalf("ListLatestTemplates: %+v", all)
	}
}

func testSettings(t *testing.T, s Store) {
	st := s.Settings()
	_, err := st.GetSetting(ctx, "vapid")
	wantNotFound(t, err)
	must(t, st.SetSetting(ctx, "vapid", "a"))
	must(t, st.SetSetting(ctx, "vapid", "b"))
	if v, _ := st.GetSetting(ctx, "vapid"); v != "b" {
		t.Fatalf("setting = %q", v)
	}
}
