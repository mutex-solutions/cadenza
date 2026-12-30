package storetest

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"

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
	LeftBehind() *sqlstore.LeftBehind
	LastWrite() time.Time
}

// Run runs every test against stores made by open. Each call to open must
// return an empty store.
func Run(t *testing.T, open func(t *testing.T) Store) {
	groups := []func() map[string]func(*testing.T, Store){
		storeTests, deviceApprovalTests, libraryTests, accountTests, jointEditTests, filePurgeTests, copyPurgeTests,
		fileLossTests, lateS3Tests, exportFileTests, askEndTests, agentArchiveTests, lastWriteTests,
		draftTests, fileKeepingTests, undeleteTests, editingTests,
		permissionTests, archiveTests, importIDTests, importRoomTests, importAgainTests, sharingTests, clientTests,
		unconfirmedSentTests, publicPageTests, copyLinkTests, signinTests, noteTests, handleTests, originalTests, originalListTests, giveTests, shareLinkTests, togetherTests, noteSaveTests, leftBehindTests,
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
		"OldUploadGrants":        testOldUploadGrants,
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
		"AgentReads":             testAgentReadsFollowThePolicy,
		"HiddenMark":             testHiddenMarkFollowsTheSetting,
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
		"NotifyShowsUpgrade":     testNotifyShowsUpgrade,
		"NotifyChangedDevice":    testNotifyChangedDevice,
		"NotifyKept":             testNotifyKept,
		"Reports":                testReports,
		"KeysWithoutAccount":     testKeysWithoutAccount,
		"OpenReports":            testOpenReports,
		"OpenNotices":            testOpenNotices,
		"MissingReports":         testMissingReports,
		"MissingReportsAtOnce":   testMissingReportsAtOnce,
		"MissingReportsInTurn":   testMissingReportsInTurn,
		"ReportShows":            testReportShows,
		"ReportsOfLongAddresses": testReportsOfLongAddresses,
		"ReportList":             testReportList,
		"LongReport":             testLongReport,
		"Terms":                  testTerms,
		"Retention":              testRetention,
		"KeepSharp":              testKeepSharp,
	}
}

func libraryTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"LibraryFilters":       testLibraryFilters,
		"OnlyYouIsTheSign":     testOnlyYouIsTheSign,
		"LibraryAgents":        testLibraryAgents,
		"LibraryDrawingCopy":   testLibraryDrawingCopy,
		"LibrarySharedShares":  testLibrarySharedShares,
		"HiddenShares":         testHiddenShares,
		"OneRowPerOriginal":    testOneRowPerOriginal,
		"LibraryTieOrder":      testLibraryTieOrder,
		"ReplyTieOrder":        testReplyTieOrder,
		"SendSpeaker":          testSendSpeaker,
		"NewDraftTexts":        testNewDraftTexts,
		"LibraryRows":          testLibraryRows,
		"LibrarySessionCounts": testLibrarySessionCounts,
		"LibraryPagesStable":   testLibraryPagesStable,
	}
}

func accountTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"Accounts":       testAccounts,
		"SigninAgain":    testSigninAgain,
		"InviteLinks":    testInviteLinks,
		"InviteSender":   testInviteSender,
		"InviteStopLink": testInviteStopLink,
		"Invites":        testInvites,
		"InviteStop":     testInviteStopLifted,
		"StopAddresses":  testInviteStopAddresses,
		"ReportsAndLog":  testReportsAndLog,
		"ReportReason":   testReportReason,
		"ReportHandler":  testReportHandler,
		"OwnersWithout":  testOwnersWithoutAccount,
	}
}

func sharingTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"ShareHosts":           testShareHosts,
		"SharingLimits":        testSharingLimits,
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
	open, err := r.ListThreads(ctx, owner, false, 10)
	must(t, err)
	all, err := r.ListThreads(ctx, owner, true, 10)
	must(t, err)
	own, err := r.Continuable(ctx, permissiondomain.Viewer{Owner: owner, MachineID: mID, SessionID: sID}, 10)
	must(t, err)
	none, err := r.Continuable(ctx, permissiondomain.Viewer{Owner: owner, MachineID: mID, SessionID: "s_other"}, 10)
	must(t, err)
	if len(open) != 1 || len(all) != 2 || len(own) != 1 || len(none) != 0 {
		t.Fatalf("list sizes: open %d all %d own %d other %d", len(open), len(all), len(own), len(none))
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
	for _, ids := range [][]string{{"r2", "r1"}, {"missing", "r2", "r1"}, {"missing", "other", "r2"}, {"a", "b", "c", "r2"}} {
		got, err := r.GetPostByRetry(ctx, owner, sID, ids[0], ids[1:]...)
		must(t, err)
		if got.ID != p2.ID || len(got.Attachments) != 1 {
			t.Errorf("retry %v: got %s with %d attachments, want second post with one", ids, got.ID, len(got.Attachments))
		}
	}
	_, err = r.GetPostByRetry(ctx, owner, "another-session", "r1", "r2")
	wantNotFound(t, err)
	_, err = r.GetPostByRetry(ctx, "another-owner", sID, "r1", "r2")
	wantNotFound(t, err)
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

// markWaiting stores that the agent is blocked on q, which stays open.
func markWaiting(t *testing.T, r library.Store, q *library.Question) {
	t.Helper()
	q.Waiting = true
	must(t, r.UpdateQuestion(ctx, q))
	if got, err := r.GetQuestion(ctx, q.Owner, q.ID); err != nil || !got.Waiting || !got.Open() || got.ClosedAt != nil {
		t.Fatalf("an open question that is waited for: %+v %v", got, err)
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
	markWaiting(t, r, q2)
	notifyOpenQuestion(t, s, th.ID, q.ID, q2.ID)
	notifyArchivedQuestion(t, s, th, q2.ID)
	notifySettled(t, s)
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
