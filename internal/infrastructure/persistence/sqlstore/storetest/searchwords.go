package storetest

import (
	"database/sql"
	"slices"
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// searchTests are the search cases. They run on their own too (Search), on a
// Postgres database whose locale knows no letter outside ASCII.
func searchTests() map[string]func(*testing.T, Store) {
	tests := map[string]func(*testing.T, Store){
		"LibrarySearch":        testLibrarySearch,
		"LibraryHostile":       testLibraryHostile,
		"LibraryHostileWords":  testLibraryHostileWords,
		"SearchFollowsTitle":   testSearchFollowsTitle,
		"LongestTitle":         testLongestTitle,
		"TemplateTitle":        testTemplateTitle,
		"SearchNonLatin":       testSearchNonLatin,
		"SearchInsideRuns":     testSearchInsideRuns,
		"SearchSigns":          testSearchSigns,
		"SearchDecomposed":     testSearchDecomposed,
		"SearchWithoutAccents": testSearchWithoutAccents,
		"SearchPlaceNames":     testSearchPlaceNames,
		"SearchAgentNames":     testSearchAgentNames,
		"SearchPageTitles":     testSearchPageTitles,
	}
	for name, fn := range searchContentTests() {
		tests[name] = fn
	}
	return tests
}

// Search runs only the search cases against stores made by open.
func Search(t *testing.T, open func(t *testing.T) Store) {
	for name, fn := range searchTests() {
		t.Run(name, func(t *testing.T) { fn(t, open(t)) })
	}
}

// search is a query and the titles it must find, in any order.
type search struct {
	q    string
	want []string
}

// checkSearches searches who's library for each query as typed composed (NFC)
// and decomposed (NFD). Titles are compared composed.
func checkSearches(t *testing.T, s Store, who kernel.OwnerID, searches []search) {
	t.Helper()
	for _, c := range searches {
		for _, q := range []string{norm.NFC.String(c.q), norm.NFD.String(c.q)} {
			places, err := s.Library().LibraryPlaces(ctx, who)
			must(t, err)
			words := library.SearchWords(q)
			rows, err := s.Library().LibraryPage(ctx, who, library.PageQuery{
				Filter: library.Filter{Words: words, Places: places.Match(words, searchtext.Name, accessdomain.AgentLabel)}, Limit: 100})
			must(t, err)
			got := []string{}
			for _, r := range rows {
				got = append(got, norm.NFC.String(r.Title))
			}
			slices.Sort(got)
			want := append([]string{}, c.want...)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("search %q (%+q) finds %q, want %q", c.q, q, got, want)
			}
		}
	}
}

func createTitled(t *testing.T, s Store, titles ...string) (threads []*library.Thread) {
	t.Helper()
	mID, sID := seed(t, s)
	for _, title := range titles {
		th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, title, t0)
		th.Title = title // Include titles stored before composition on write.
		must(t, s.Library().CreateThread(ctx, th))
		threads = append(threads, th)
	}
	return threads
}

// Words in any script are found whole and by their start, whatever the
// database's locale takes for a letter (issue #347).
func testSearchNonLatin(t *testing.T, s Store) {
	const (
		viet, jp, kana = "QA files tiếng Việt", "日本語 テスト", "がぎぐ メモ"
		zh, ko, ru     = "北京会议（草稿）", "한국어 보고서", "Йогурт план"
		th, hi, plain  = "ที่ดี report", "हिन्दी notes", "Weekly files"
	)
	createTitled(t, s, viet, jp, kana, zh, ko, ru, th, hi, plain)
	checkSearches(t, s, owner, []search{
		{"tiếng Việt", []string{viet}}, {"việt", []string{viet}}, {"VIỆT", []string{viet}}, {"files", []string{viet, plain}},
		{"日本語", []string{jp}}, {"日本", []string{jp}}, {"テスト", []string{jp}}, {"本語", []string{jp}},
		// A voiced kana is another letter, not an accent.
		{"がぎ", []string{kana}}, {"か", nil}, {"かき", nil},
		{"北京", []string{zh}}, {"草稿", []string{zh}},
		{"한국어", []string{ko}}, {"보고", []string{ko}},
		// So is й.
		{"йогурт", []string{ru}}, {"иогурт", nil}, {"ПЛАН", []string{ru}},
		{"ที่ดี", []string{th}}, {"हिन्दी", []string{hi}},
	})
}

// A word is found inside text that has no spaces between words; in other
// scripts by its start only.
func testSearchInsideRuns(t *testing.T, s Store) {
	const (
		viet, zh, jp = "Kế hoạch quý", "北京会议草稿", "東京サーバー設定"
		th, ar, date = "ฉันกินข้าวแล้ว", "خطة الإطلاق", "2026年12月報告"
	)
	createTitled(t, s, viet, zh, jp, th, ar, date)
	checkSearches(t, s, owner, []search{
		{"会议", []string{zh}}, {"议", []string{zh}}, {"稿", []string{zh}}, {"京会议草", []string{zh}}, {"会草", nil}, {"京北", nil},
		{"京", []string{zh, jp}}, {"サーバー", []string{jp}}, {"バー設", []string{jp}}, {"ハー", nil},
		{"ข้าว", []string{th}}, {"กินข", []string{th}}, {"แล้ว", []string{th}}, {"ขาว", nil},
		{"12月", []string{date}}, {"2026", []string{date}}, {"報告", []string{date}}, {"3月", nil},
		{"hoach", []string{viet}}, {"hoạch", []string{viet}}, {"oach", nil},
		{"الإطلاق", []string{ar}}, {"خط", []string{ar}}, {"طلاق", nil},
	})
}

// An emoji is found like a letter. Signs the index doesn't hold find only the
// names that have them, never everything.
func testSearchSigns(t *testing.T, s Store) {
	const launch, done, plain = "🚀 Launch", "Done ✅🔥 100%", "Weekly"
	createTitled(t, s, launch, done, plain)
	m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: owner, Name: "ci%box", KeyHash: kernel.NewID("k"), CreatedAt: t0, LastSeenAt: t0}
	must(t, s.Access().CreateMachine(ctx, m))
	_, sID := seedOn(t, s, m.ID)
	must(t, s.Library().CreateThread(ctx, library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: m.ID}, "Here", t0)))
	checkSearches(t, s, owner, []search{
		{"🚀", []string{launch}}, {"🔥", []string{done}}, {"✅", []string{done}}, {"🐢", nil}, {"done 🔥", []string{done}},
		{"%", []string{"Here"}}, {"_", nil}, {"!!", nil}, {"‼️", nil}, {"100%", []string{done}}, {"  ", []string{launch, done, plain, "Here"}},
	})
}

// A title or a file name with its accents as separate characters, as macOS
// writes them, is found by the words typed either way (issue #361).
func testSearchDecomposed(t *testing.T, s Store) {
	const title, other = "Báo cáo tháng Chạp", "Weekly"
	ths := createTitled(t, s, norm.NFD.String(title), other)
	must(t, s.Library().CreatePost(ctx, &library.Post{ID: "p_nfd", Owner: owner, ThreadID: ths[1].ID, Seq: 1, SessionID: ths[1].SessionID,
		RetryID: "r_nfd", CreatedAt: t0, Attachments: []library.Attachment{{File: &media.FileRef{SHA256: sha('a'), Size: 1,
			Type: media.TypePNG, Name: norm.NFD.String("Biên bản họp が.png")}}}}))
	checkSearches(t, s, owner, []search{
		{"báo cáo", []string{title}}, {title, []string{title}}, {"chạp", []string{title}}, {"thá", []string{title}},
		{"biên bản", []string{other}}, {"họp", []string{other}}, {"png", []string{other}}, {"が", []string{other}},
	})
	// The title stays as it was written.
	got, err := s.Library().GetThread(ctx, owner, ths[0].ID)
	must(t, err)
	if got.Title != norm.NFD.String(title) {
		t.Errorf("the stored title changed to %+q", got.Title)
	}
	// A rename forgets the old words, with and without accents.
	got.Title = "Kế hoạch"
	must(t, s.Library().UpdateThread(ctx, got))
	checkSearches(t, s, owner, []search{{"báo", nil}, {"bao", nil}, {"kế", []string{"Kế hoạch"}}, {"ke", []string{"Kế hoạch"}}})
}

// A word typed without accents finds the accented one; typed with them it
// finds only that (issue #373).
func testSearchWithoutAccents(t *testing.T, s Store) {
	const plan, ke, resume, lodz, greek = "Kế hoạch Đà Nẵng", "Kệ sách", "Café Résumé", "Łódź smørrebrød", "Αθήνα"
	createTitled(t, s, plan, ke, resume, lodz, greek, "Kernel")
	checkSearches(t, s, owner, []search{
		{"ke hoach", []string{plan}}, {"da nang", []string{plan}}, {"DA NANG", []string{plan}}, {"kế hoach", []string{plan}},
		{"ke", []string{plan, ke, "Kernel"}}, {"kế", []string{plan}}, {"kệ", []string{ke}}, {"kê", nil},
		{"đà", []string{plan}}, {"đa", nil}, {"Kế hoạch Đà Nẵng", []string{plan}},
		{"resume", []string{resume}}, {"résumé", []string{resume}}, {"cafe", []string{resume}},
		{"lodz", []string{lodz}}, {"smorre", []string{lodz}}, {"αθηνα", []string{greek}},
	})
}

// Machine, agent and repo names follow the same rules as titles.
func testSearchPlaceNames(t *testing.T, s Store) {
	m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: owner, Name: norm.NFD.String("Máy Đà Nẵng"), KeyHash: kernel.NewID("k"),
		CreatedAt: t0, LastSeenAt: t0}
	must(t, s.Access().CreateMachine(ctx, m))
	_, sID := seedOn(t, s, m.ID)
	must(t, s.Library().CreateThread(ctx, library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: m.ID}, "x", t0)))
	checkSearches(t, s, owner, []search{{"nẵng", []string{"x"}}, {"ẵng", []string{"x"}}, {"da nang", []string{"x"}}, {"nắng", nil}})
}

func testSearchAgentNames(t *testing.T, s Store) {
	mID, sID := seed(t, s)
	as := &accessdomain.AgentSession{ID: kernel.NewID("s"), Owner: owner, MachineID: mID, Agent: "dsh",
		ExternalID: kernel.NewID("x"), KeyHash: kernel.NewID("k"), CreatedAt: t0, LastUsedAt: t0}
	must(t, s.Access().CreateAgentSession(ctx, as))
	for id, title := range map[string]string{sID: "Plan", as.ID: "Draft"} {
		must(t, s.Library().CreateThread(ctx, library.NewThread(library.Actor{Owner: owner, SessionID: id, MachineID: mID}, title, t0)))
	}
	checkSearches(t, s, owner, []search{
		{"deepseek", []string{"Draft"}}, {"DeepSeek Harness", []string{"Draft"}}, {"seek dra", []string{"Draft"}},
		{"dsh", []string{"Draft"}}, {"claude code", []string{"Plan"}}, {"claude harness", nil},
	})
}

// SearchAfterImport checks an imported account is found by the same words:
// an export doesn't carry the search words, the import makes them.
func SearchAfterImport(t *testing.T, from, to Store) {
	const plan = "Kế hoạch Đà Nẵng"
	ths := createTitled(t, from, norm.NFD.String(plan))
	must(t, from.Library().CreatePost(ctx, &library.Post{ID: "p_1", Owner: owner, ThreadID: ths[0].ID, Seq: 1, SessionID: ths[0].SessionID,
		RetryID: "r_1", CreatedAt: t0, Attachments: []library.Attachment{{Template: "checklist"}}}))
	must(t, to.Archive().ImportRows(ctx, mover, nil, tablesOf(export(t, from, owner))))
	checkSearches(t, to, mover, []search{{"kế", []string{plan}}, {"da nang", []string{plan}}, {"check", []string{plan}}})
}

// beforeSearchWords is the last schema version that left splitting titles
// into words to the database.
const beforeSearchWords = 32

// SeedOldSearch brings the empty db to the schema before search words and
// adds artifacts to it.
func SeedOldSearch(t *testing.T, db *sql.DB, engine string) {
	t.Helper()
	must(t, sqlstore.MigrateTo(ctx, db, engine, beforeSearchWords))
	const cols = `INSERT INTO threads (id, owner_id, session_id, machine_id, title, block_names, status, next_seq, created_at, updated_at) VALUES `
	for _, row := range []string{
		`('t_1', 'o_1', 's', 'm', 'Kế hoạch Đà Nẵng', 'plan steps', 'active', 1, 1, 1)`,
		`('t_2', 'o_1', 's', 'm', '` + norm.NFD.String("Báo cáo") + `', '', 'active', 1, 2, 2)`,
		`('t_3', 'o_1', 's', 'm', '日本語', '` + norm.NFD.String("họp.pdf") + `', 'active', 1, 3, 3)`,
		`('t_4', 'o_1', 's', 'm', '', '', 'active', 1, 4, 4)`,
	} {
		if _, err := db.ExecContext(ctx, cols+row); err != nil {
			t.Fatal(err)
		}
	}
}

// CheckOldSearch checks search finds what SeedOldSearch added, once
// upgraded, and follows a rename.
func CheckOldSearch(t *testing.T, s Store) {
	t.Helper()
	const plan = "Kế hoạch Đà Nẵng"
	checkSearches(t, s, owner, []search{{"kế", []string{plan}}, {"da nang", []string{plan}}, {"steps", []string{plan}},
		{"báo cáo", []string{"Báo cáo"}}, {"bao", []string{"Báo cáo"}}, {"日本", []string{"日本語"}}, {"本語", []string{"日本語"}}, {"họp", []string{"日本語"}},
		{"pdf", []string{"日本語"}}, {"x", nil}})
	th, err := s.Library().GetThread(ctx, owner, "t_1")
	must(t, err)
	th.Title = "Renamed"
	must(t, s.Library().UpdateThread(ctx, th))
	checkSearches(t, s, owner, []search{{"kế", nil}, {"ke", nil}, {"renamed", []string{"Renamed"}}, {"steps", []string{"Renamed"}}})
}
