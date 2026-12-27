package storetest

// Search inside the content: the text of the newest version, questions,
// what the owner wrote and the agent's replies, on both engines.

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func searchContentTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"ContentFound":         testContentFound,
		"ContentVietnamese":    testContentVietnamese,
		"ContentAcrossPlaces":  testContentAcrossPlaces,
		"ContentOwnAccount":    testContentOwnAccount,
		"ContentNewestVersion": testContentNewestVersion,
		"ContentPages":         testContentPages,
		"ContentLongText":      testContentLongText,
		"ContentInsideRuns":    testContentInsideRuns,
		"ContentWholeWord":     testContentWholeWord,
		"ContentHostileWords":  testContentHostileWords,
		"ContentTakenBack":     testContentTakenBack,
		"ContentUndelete":      testContentUndelete,
		"ContentWholePage":     testContentWholePage,
		"ContentEveryResult":   testContentEveryResult,
		"ContentSlotNames":     testContentSlotNames,
		"ContentOfCopies":      testContentOfCopies,
	}
}

// content is an artifact of the owner to put text into.
type content struct {
	t   *testing.T
	s   Store
	th  *library.Thread
	seq int
}

func newContent(t *testing.T, s Store, who kernel.OwnerID, title string) *content {
	t.Helper()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: who, SessionID: sID, MachineID: mID}, title, t0)
	must(t, s.Library().CreateThread(ctx, th))
	return &content{t: t, s: s, th: th}
}

// version adds a version with a summary and one filled template.
func (c *content) version(summary, data string) {
	c.t.Helper()
	c.post(library.Post{Summary: summary, Attachments: []library.Attachment{{Template: "notes", Version: 1, Data: []byte(data), View: []byte(`{}`)}}})
}

func (c *content) post(p library.Post) {
	c.t.Helper()
	c.seq++
	p.ID, p.Owner, p.ThreadID, p.Seq, p.SessionID = kernel.NewID("p"), c.th.Owner, c.th.ID, c.seq, c.th.SessionID
	p.RetryID, p.CreatedAt = kernel.NewID("retry"), t0
	must(c.t, c.s.Library().CreatePost(ctx, &p))
}

func (c *content) question(text string, choices ...string) {
	c.t.Helper()
	q := &library.Question{ID: kernel.NewID("q"), Owner: c.th.Owner, ThreadID: c.th.ID, SessionID: c.th.SessionID, Text: text, Choices: choices,
		Status: librarydomain.QuestionOpen, RetryID: kernel.NewID("retry"), CreatedAt: t0}
	must(c.t, c.s.Library().CreateQuestion(ctx, q))
}

func (c *content) reply(kind, choice, text string) string {
	c.t.Helper()
	r := &library.Reply{ID: kernel.NewID("r"), Owner: c.th.Owner, ThreadID: c.th.ID, SessionID: c.th.SessionID, Kind: kind, Choice: choice,
		Text: text, Seq: int64(c.seq*100 + 1), CreatedAt: t0}
	c.seq++
	must(c.t, c.s.Library().CreateReply(ctx, r))
	return r.ID
}

// places searches who's library for q and returns, per title found, the
// places that matched as "kind" or "kind:page id:page title".
func places(t *testing.T, s Store, who kernel.OwnerID, q string) map[string][]string {
	t.Helper()
	words := library.SearchWords(q)
	rows, err := s.Library().LibraryPage(ctx, who, library.PageQuery{Filter: library.Filter{Words: words}, Limit: 100})
	must(t, err)
	out, ids, titles := map[string][]string{}, []string{}, map[string]string{}
	for _, r := range rows {
		out[r.Title] = []string{}
		ids = append(ids, r.ID)
		titles[r.ID] = r.Title
	}
	found, err := s.Library().LibraryFound(ctx, who, ids, words)
	must(t, err)
	for id, parts := range found {
		for _, p := range parts {
			name := p.Kind
			if p.PageID != "" {
				name += ":" + p.PageID + ":" + p.PageTitle
			}
			if !slices.Contains(out[titles[id]], name) {
				out[titles[id]] = append(out[titles[id]], name)
			}
		}
	}
	return out
}

func wantPlaces(t *testing.T, s Store, who kernel.OwnerID, q string, want map[string][]string) {
	t.Helper()
	got := places(t, s, who, q)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("search %q finds %v, want %v", q, got, want)
	}
}

// Each place text is in is found, and named: the version's summary and its
// template's values, a question with its choices, what the owner wrote, and
// the agent's reply to it. Names of slots and file references are not text.
func testContentFound(t *testing.T, s Store) {
	c := newContent(t, s, owner, "Release")
	c.version("Ship the *harbour* build", `{"steps": ["Tag the lighthouse commit", {"aside": "then anchor"}],
"shot": {"sha256": "`+sha('a')+`", "name": "pier.png", "type": "image/png", "size": 1}, "count": 3}`)
	c.question("Which quay do we use?", "North mole", "South mole")
	rep := c.reply(librarydomain.ReplyAnswer, "North mole", "because of the tide")
	must(t, s.Library().SetAgentReply(ctx, owner, rep, "Booked the berth by the house", t0))
	proposal := &library.Question{ID: kernel.NewID("q"), Owner: owner, ThreadID: c.th.ID, SessionID: c.th.SessionID, Text: "Agreed?",
		Detail: library.QuestionDetail{Proposal: "Paint the buoy", Reason: "it rusts"}, Status: librarydomain.QuestionOpen, RetryID: kernel.NewID("retry"), CreatedAt: t0}
	must(t, s.Library().CreateQuestion(ctx, proposal))
	must(t, s.Library().CreateReply(ctx, &library.Reply{ID: kernel.NewID("r"), Owner: owner, ThreadID: c.th.ID, SessionID: c.th.SessionID,
		QuestionID: proposal.ID, Kind: librarydomain.ReplyAnswer, Decision: librarydomain.DecisionApprove, Note: "only in green", Seq: 9000, CreatedAt: t0}))
	canvas := newContent(t, s, owner, "Notes")
	canvas.post(library.Post{Summary: "# Tide table\n\nHigh water at **dawn**."})
	newContent(t, s, owner, "Empty")

	text, question, answer, reply := []string{librarydomain.FoundText}, []string{librarydomain.FoundQuestion}, []string{librarydomain.FoundAnswer}, []string{librarydomain.FoundReply}
	for q, want := range map[string]map[string][]string{
		"harbour":    {"Release": text},
		"lighthouse": {"Release": text},
		"LIGHT":      {"Release": text},
		"anchor":     {"Release": text},
		"quay":       {"Release": question},
		"south":      {"Release": question},
		"tide":       {"Release": answer, "Notes": text},
		"north":      {"Release": {librarydomain.FoundQuestion, librarydomain.FoundAnswer}},
		"berth":      {"Release": reply},
		"buoy":       {"Release": question},
		"rusts":      {"Release": question},
		"green":      {"Release": answer},
		"dawn":       {"Notes": text},
		// The end of a word is no match: "lighthouse" in the text is not named.
		"house": {"Release": reply},
		// A slot's name and a file's name and type are not found in the content.
		// A top-level slot name finds the artifact, as before, but is no place in it.
		"steps": {"Release": {}}, "aside": {}, "image": {}, "ouse": {}, "pier": {},
	} {
		wantPlaces(t, s, owner, q, want)
	}
}

// Vietnamese text is found typed with accents, without them, and with the
// accents as separate characters. A tone can move, but not change.
func testContentVietnamese(t *testing.T, s Store) {
	c := newContent(t, s, owner, "Plan")
	c.version("", `{"body": "Kế hoạch triển khai ở Đà Nẵng, phường Hải Châu, Thủy Hòa"}`)
	c.reply(librarydomain.ReplyComment, "", "Đồng ý, làm ngay")
	other := newContent(t, s, owner, "Other")
	other.version("", `{"body": "ke hoach khac"}`)
	checkSearches(t, s, owner, []search{
		{"kế hoạch", []string{"Plan"}}, {"ke hoach", []string{"Plan", "Other"}}, {"Đà Nẵng", []string{"Plan"}}, {"da nang", []string{"Plan"}},
		{"phuong", []string{"Plan"}}, {"phường hải", []string{"Plan"}}, {"đồng ý", []string{"Plan"}}, {"dong y", []string{"Plan"}},
		{"DONG", []string{"Plan"}}, {"triển", []string{"Plan"}}, {"trien khai", []string{"Plan"}}, {"khác", nil}, {"khac", []string{"Other"}},
		{"kế hoach khac", nil}, {"thuỷ HOÀ", []string{"Plan"}}, {"hoá", nil},
	})
	wantPlaces(t, s, owner, "thuỷ", map[string][]string{"Plan": {librarydomain.FoundText}})
	newContent(t, s, owner, "Khoẻ và Uỷ")
	checkSearches(t, s, owner, []search{{"KHỎE ỦY", []string{"Khoẻ và Uỷ"}}, {"khoé", nil}})
}

// Every word must match, each anywhere in the artifact: the title, a block
// name, the text, an answer.
func testContentAcrossPlaces(t *testing.T, s Store) {
	c := newContent(t, s, owner, "Harbour plan")
	c.version("", `{"body": "dredge the channel"}`)
	c.reply(librarydomain.ReplyNote, "", "ask the pilot")
	checkSearches(t, s, owner, []search{
		{"harbour dredge", []string{"Harbour plan"}}, {"dredge pilot", []string{"Harbour plan"}}, {"plan channel pilot notes", []string{"Harbour plan"}},
		{"harbour dredge missing", nil}, {"dredge pilot crane", nil},
	})
}

// A search reads only the account's own index, whatever ids it is given.
func testContentOwnAccount(t *testing.T, s Store) {
	const stranger = kernel.OwnerID("o_2")
	mine := newContent(t, s, owner, "Mine")
	mine.version("secret harbour", `{"body": "lighthouse"}`)
	mine.reply(librarydomain.ReplyAnswer, "", "lighthouse keeper")
	wantPlaces(t, s, stranger, "lighthouse", map[string][]string{})
	wantPlaces(t, s, stranger, "harbour", map[string][]string{})
	found, err := s.Library().LibraryFound(ctx, stranger, []string{mine.th.ID}, []string{"lighthouse"})
	must(t, err)
	if len(found) != 0 {
		t.Errorf("another account reads %v", found)
	}
	theirs := newContent(t, s, stranger, "Theirs")
	theirs.version("", `{"body": "lighthouse"}`)
	wantPlaces(t, s, owner, "lighthouse", map[string][]string{"Mine": {librarydomain.FoundText, librarydomain.FoundAnswer}})
	wantPlaces(t, s, stranger, "lighthouse", map[string][]string{"Theirs": {librarydomain.FoundText}})
}

// The newest version is the one searched; a post that is only a question
// does not replace it and is found as a question.
func testContentNewestVersion(t *testing.T, s Store) {
	c := newContent(t, s, owner, "Draft")
	c.version("first harbour", `{"body": "old lighthouse"}`)
	c.version("second quay", `{"body": "new beacon"}`)
	c.post(library.Post{Question: true, Summary: "choose a mooring", Attachments: []library.Attachment{{Template: "options", Version: 1,
		Data: []byte(`{"options": ["buoy", "pontoon"]}`)}}})
	for q, want := range map[string]map[string][]string{
		"harbour": {}, "lighthouse": {}, "old": {},
		"quay":    {"Draft": {librarydomain.FoundText}},
		"beacon":  {"Draft": {librarydomain.FoundText}},
		"mooring": {"Draft": {librarydomain.FoundQuestion}},
		"pontoon": {"Draft": {librarydomain.FoundQuestion}},
	} {
		wantPlaces(t, s, owner, q, want)
	}
}

// A version with pages is found page by page, and the place names the page:
// pages written directly, and a saved template's pages from its stored view.
func testContentPages(t *testing.T, s Store) {
	written := newContent(t, s, owner, "Review")
	written.post(library.Post{Attachments: []library.Attachment{{Template: "@pages", Version: 1, Data: []byte(`{"$pages": [
{"id": "start", "title": "Overview", "blocks": [{"name": "intro", "block": "text", "value": "Read the harbour plan"}]},
{"id": "plan", "title": "Kế hoạch", "group": "Details", "blocks": [
  {"name": "steps", "block": "list", "label": "Build order", "value": ["Dredge the channel", "Raise the beacon"]},
  {"name": "pic", "block": "image", "value": {"sha256": "` + sha('b') + `", "name": "crane.png", "type": "image/png", "size": 1}}]}]}`)}}})
	saved := newContent(t, s, owner, "Saved")
	saved.post(library.Post{Attachments: []library.Attachment{{Template: "release-review", Version: 1,
		Data: []byte(`{"intro": "Welcome aboard", "steps": ["Dredge twice"], "checks": "Sound the depth"}`),
		View: []byte(`{"template": "release-review", "version": 1, "slots": [{"name": "intro"}, {"name": "steps"}, {"name": "checks"}],
"pages": [{"id": "start", "title": "Review", "slots": ["intro"]}, {"id": "plan", "title": "Plan", "group": "Work", "slots": ["steps", "checks"]}]}`)}}})
	for q, want := range map[string]map[string][]string{
		"harbour":  {"Review": {"text:start:Overview"}},
		"beacon":   {"Review": {"text:plan:Kế hoạch"}},
		"dredge":   {"Review": {"text:plan:Kế hoạch"}, "Saved": {"text:plan:Plan"}},
		"ke hoach": {"Review": {"text:plan:Kế hoạch"}},
		"details":  {"Review": {"text:plan:Kế hoạch"}},
		"build":    {"Review": {"text:plan:Kế hoạch"}},
		"aboard":   {"Saved": {"text:start:Review"}},
		"depth":    {"Saved": {"text:plan:Plan"}},
		"work":     {"Saved": {"text:plan:Plan"}},
		// Both words, on different pages of one artifact.
		"harbour beacon": {"Review": {"text:start:Overview", "text:plan:Kế hoạch"}},
		// Ids, block kinds and names, and file names are not text.
		"start": {}, "list": {}, "crane": {}, "intro": {"Saved": {}},
	} {
		wantPlaces(t, s, owner, q, want)
	}
}

// A text longer than one index row holds is found to its last word.
func testContentLongText(t *testing.T, s Store) {
	var b strings.Builder
	for i := range 9000 {
		fmt.Fprintf(&b, "word%05d ", i)
	}
	c := newContent(t, s, owner, "Long")
	c.version(b.String()+"lighthouse", `{}`)
	for _, q := range []string{"word00000", "word04567", "word08999", "lighthouse"} {
		wantPlaces(t, s, owner, q, map[string][]string{"Long": {librarydomain.FoundText}})
	}
}

// A word inside text without spaces is found and its place named, also when
// the text needs several index rows and the word's pieces are in two of them.
func testContentInsideRuns(t *testing.T, s Store) {
	var b strings.Builder
	for i := range 6000 {
		b.WriteRune(rune('一' + 3*i))
	}
	long := newContent(t, s, owner, "Long")
	long.version("会议，"+b.String()+"，会议室🚀", `{}`)
	thai := newContent(t, s, owner, "Thai")
	thai.version("", `{"body": "ฉันกินข้าวแล้ว"}`)
	thai.question("明日の予定は？")
	lib := libraryOver(s.Library())
	for q, want := range map[string]map[string]string{
		"会议室": {"Long": librarydomain.FoundText}, "议室": {"Long": librarydomain.FoundText}, "🚀": {"Long": librarydomain.FoundText},
		"ข้าว": {"Thai": librarydomain.FoundText}, "予定": {"Thai": librarydomain.FoundQuestion}, "室议": {}, "%": {},
	} {
		page, err := lib.Library(ctx, owner, library.Query{Q: q})
		must(t, err)
		got := map[string]string{}
		for _, it := range page.Items {
			got[it.Title] = ""
			if it.Found != nil {
				got[it.Title] = it.Found.In
			}
		}
		if !maps.Equal(got, want) || page.Counts.Matching != len(want) {
			t.Errorf("search %q finds %v and counts %d, want %v", q, got, page.Counts.Matching, want)
		}
	}
}

// A word is whole in one place. Two places, or the title and a file's name,
// that only together have its pairs of letters are neither listed nor
// counted; one place that has it is, also beside such halves.
func testContentWholeWord(t *testing.T, s Store) {
	split := newContent(t, s, owner, "Split")
	split.version("会议", `{}`)
	split.question("议室")
	titled := newContent(t, s, owner, "北京会议")
	titled.post(library.Post{Attachments: []library.Attachment{{File: &media.FileRef{SHA256: sha('d'), Size: 1, Type: media.TypePNG, Name: "议室.png"}}}})
	const stranger = kernel.OwnerID("o_2")
	newContent(t, s, stranger, "Theirs").version("会议室", `{}`)
	lib := libraryOver(s.Library())
	check := func(q string, want ...string) {
		t.Helper()
		page, err := lib.Library(ctx, owner, library.Query{Q: q})
		must(t, err)
		got := []string{}
		for _, it := range page.Items {
			got = append(got, it.Title)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) || page.Counts.Matching != len(want) {
			t.Errorf("search %q finds %v and counts %d, want %v", q, got, page.Counts.Matching, want)
		}
	}
	check("会议室")
	check("会议", "Split", "北京会议")
	check("京会议", "北京会议")
	// Two words may be in two places.
	check("会议 议室", "Split", "北京会议")
	whole := newContent(t, s, owner, "Whole")
	whole.version("会议", `{}`)
	whole.question("在会议室")
	check("会议室", "Whole")
	named := newContent(t, s, owner, "Named")
	named.post(library.Post{Attachments: []library.Attachment{{File: &media.FileRef{SHA256: sha('e'), Size: 1, Type: media.TypePNG, Name: "会议室.png"}}}})
	check("会议室", "Whole", "Named")
}

// No word, however written, reaches the engine's search syntax when the
// places of a match are read.
func testContentHostileWords(t *testing.T, s Store) {
	c := newContent(t, s, owner, "Plain")
	c.version("harbour", `{}`)
	for _, w := range hostileWords {
		if _, err := s.Library().LibraryFound(ctx, owner, []string{c.th.ID}, []string{w, "harbour"}); err != nil {
			t.Errorf("word %q: %v", w, err)
		}
		if _, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: library.Filter{Words: []string{w}}, Limit: 10}); err != nil {
			t.Errorf("word %q: %v", w, err)
		}
	}
	quoted := []string{`harbour" OR "x`}
	found, err := s.Library().LibraryFound(ctx, owner, []string{c.th.ID}, quoted)
	must(t, err)
	if got := library.PickFound("Plain", quoted, found[c.th.ID]); got != nil {
		t.Errorf("a quoted word matched: %+v", got)
	}
}

// An answer the owner took back is not found any more.
func testContentTakenBack(t *testing.T, s Store) {
	c := newContent(t, s, owner, "Ask")
	c.version("", `{}`)
	rep := c.reply(librarydomain.ReplyAnswer, "", "lighthouse")
	wantPlaces(t, s, owner, "lighthouse", map[string][]string{"Ask": {librarydomain.FoundAnswer}})
	ok, err := s.Library().TakeBackReply(ctx, owner, rep)
	must(t, err)
	if !ok {
		t.Fatal("the reply was not taken back")
	}
	wantPlaces(t, s, owner, "lighthouse", map[string][]string{})
}

// A deleted artifact is not found; undoing the delete brings its text back.
func testContentUndelete(t *testing.T, s Store) {
	lib := libraryOver(s.Library())
	c := newContent(t, s, owner, "Gone")
	c.version("harbour", `{"body": "lighthouse"}`)
	c.question("which quay?")
	c.reply(librarydomain.ReplyNote, "", "the pilot knows")
	all := map[string]map[string][]string{
		"lighthouse": {"Gone": {librarydomain.FoundText}}, "quay": {"Gone": {librarydomain.FoundQuestion}}, "pilot": {"Gone": {librarydomain.FoundAnswer}},
	}
	for q, want := range all {
		wantPlaces(t, s, owner, q, want)
	}
	must(t, lib.Delete(ctx, owner, c.th.ID))
	for q := range all {
		wantPlaces(t, s, owner, q, map[string][]string{})
	}
	must(t, lib.Restore(ctx, owner, c.th.ID))
	for q, want := range all {
		wantPlaces(t, s, owner, q, want)
	}
}

// A page too long for one index row is still one place: the row names the
// page that has both words, though they are far apart in it.
func testContentWholePage(t *testing.T, s Store) {
	var a, b strings.Builder
	for i := range 1900 {
		fmt.Fprintf(&a, "first%04d ", i)
		fmt.Fprintf(&b, "last%04d ", i)
	}
	c := newContent(t, s, owner, "Long")
	c.post(library.Post{Attachments: []library.Attachment{{Template: "@pages", Version: 1, Data: fmt.Appendf(nil, `{"$pages": [
{"id": "one", "title": "One", "blocks": [{"block": "text", "value": "harbour"}]},
{"id": "two", "title": "Two", "blocks": [{"block": "text", "value": "harbour %s"}, {"block": "text", "value": "%squay"}]}]}`, a.String(), b.String())}}})
	words := library.SearchWords("harbour quay")
	rows, err := s.Library().LibraryFound(ctx, owner, []string{c.th.ID}, words)
	must(t, err)
	if got := library.PickFound("Long", words, rows[c.th.ID]); got == nil || got.Page != "two" {
		t.Errorf("the row names %+v, want page two; places %+v", got, rows[c.th.ID])
	}
}

// Every result of a content search is listed once over the pages of the
// library, says where the word is, and is counted.
func testContentEveryResult(t *testing.T, s Store) {
	for i := range 7 {
		newContent(t, s, owner, fmt.Sprintf("Report %d", i)).version("starboard", `{}`)
	}
	lib, q, seen := libraryOver(s.Library()), library.Query{Limit: 2, Q: "starboard"}, map[string]bool{}
	for {
		p, err := lib.Library(ctx, owner, q)
		must(t, err)
		if q.Cursor == "" && (p.Counts == nil || p.Counts.Matching != 7) {
			t.Fatalf("counts: %+v", p.Counts)
		}
		for _, it := range p.Items {
			if it.Found == nil || seen[it.ID] {
				t.Fatalf("listed twice, or without its place: %+v", it)
			}
			seen[it.ID] = true
		}
		if q.Cursor = p.Next; q.Cursor == "" {
			break
		}
	}
	if len(seen) != 7 {
		t.Errorf("%d results, want 7", len(seen))
	}
}

// A template may name a slot like a field of a file; its text is found.
func testContentSlotNames(t *testing.T, s Store) {
	def, err := template.ParseDefinition([]byte(`{"name": "digest-report", "use_for": "Reports", "guide": "Fill it", "slots": [
{"name": "sha256", "block": "text", "required": true}, {"name": "body", "block": "text"}], "example": {"sha256": "checksum", "body": "lighthouse"}}`))
	must(t, err)
	view, err := def.Render(def.Example, plainText{})
	must(t, err)
	c := newContent(t, s, owner, "Digest")
	c.post(library.Post{Attachments: []library.Attachment{{Template: def.Name, Version: 1, Data: def.Example, View: view}}})
	for _, q := range []string{"lighthouse", "checksum"} {
		wantPlaces(t, s, owner, q, map[string][]string{"Digest": {librarydomain.FoundText}})
	}
}

// A copy others sent is found by its title only: no search, list or count
// reads its summary or text, also when an own artifact matches the same word.
func testContentOfCopies(t *testing.T, s Store) {
	c := sharedCopy(sharedCopySpec{id: "c_sent", title: "Sent plan 北京会议室", at: fixtureNow})
	c.Content.Summary = "harbour"
	c.Content.Post.Summary = "lighthouse"
	must(t, s.Sharing().CreateCopy(ctx, c))
	must(t, s.Sharing().CreateRecipient(ctx, sharingdomain.NewRecipient(c.ID, owner, sharingdomain.Accept, false, fixtureNow)))
	for _, q := range []string{"harbour", "lighthouse", "sent harbour"} {
		wantPlaces(t, s, owner, q, map[string][]string{})
	}
	newContent(t, s, owner, "Mine").version("harbour", `{"body": "x"}`)
	wantPlaces(t, s, owner, "harbour", map[string][]string{"Mine": {librarydomain.FoundText}})
	// Its title follows the rules of every title: 会议室 is inside the run.
	for _, q := range []string{"sent", "会议室"} {
		wantPlaces(t, s, owner, q, map[string][]string{"Sent plan 北京会议室": {}})
	}
	counts, err := s.Library().LibraryCounts(ctx, owner, library.Filter{Words: library.SearchWords("harbour")})
	must(t, err)
	matching := 0
	for _, n := range counts {
		matching += n.Matching
	}
	if matching != 1 {
		t.Errorf("a search for a word in a copy's text counts %d, want only the own artifact", matching)
	}
}
