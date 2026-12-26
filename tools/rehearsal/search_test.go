package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

// reading is a small site whose server has read one of three artifacts.
func reading(t *testing.T) site {
	t.Helper()
	s, err := newSite(t.Context(), t.TempDir(), "reading", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(s.data(), 0o700); err != nil {
		t.Fatal(err)
	}
	must(t, s, `CREATE TABLE threads (id TEXT PRIMARY KEY, updated_at BIGINT)`, `INSERT INTO threads VALUES ('new', 3), ('old', 1), ('middle', 2)`,
		`CREATE TABLE search_read (thread_id TEXT PRIMARY KEY)`, `INSERT INTO search_read VALUES ('new')`,
		`CREATE TABLE search_parts (key INTEGER PRIMARY KEY, thread_id TEXT, words TEXT)`, `INSERT INTO search_parts VALUES (7, 'new', 'một'), (8, 'new', 'hai')`)
	return s
}

func TestProgressSaysWhatIsReadAndWhatComesLast(t *testing.T) {
	p, err := reading(t).progress()
	if err != nil {
		t.Fatal(err)
	}
	defer p.db.Close()
	if done, left, err := p.read(t.Context()); done != 1 || left != 2 || err != nil {
		t.Errorf("%d read, %d left, %v", done, left, err)
	}
	if ids, err := p.unread(t.Context()); !slices.Equal(ids, []string{"old", "middle"}) || err != nil {
		t.Errorf("unread: %q, %v", ids, err)
	}
}

func TestWaitingForTheReadingEndsWithTheServer(t *testing.T) {
	s := reading(t)
	r := run{}
	ended := &server{done: make(chan struct{}), err: errEnded}
	close(ended.done)
	if err := r.allRead(t.Context(), s, ended); err == nil || !strings.Contains(err.Error(), "ended by itself") {
		t.Errorf("a server that ended: %v", err)
	}
	must(t, s, `INSERT INTO search_read VALUES ('old'), ('middle'), ('waiting:old')`)
	if err := r.allRead(t.Context(), s, ended); err == nil {
		t.Error("an artifact whose row of the index is out of date counts as read")
	}
	must(t, s, `DELETE FROM search_read WHERE thread_id = 'waiting:old'`)
	if err := r.allRead(t.Context(), s, ended); err != nil {
		t.Errorf("everything is read: %v", err)
	}
	must(t, s, `DROP TABLE search_read`)
	if err := r.allRead(t.Context(), s, ended); err != nil {
		t.Errorf("a server from before search looked inside: %v", err)
	}
}

func TestPlacesWithWordsAreComparedWithoutTheirNumbers(t *testing.T) {
	s := reading(t)
	whole := read(t, s)
	must(t, s, `UPDATE search_parts SET key = key + 100`)
	if d := compareRows(whole, read(t, s)); len(d) != 0 {
		t.Errorf("only the numbers changed: %v", d)
	}
	must(t, s, `UPDATE search_parts SET words = 'ba' WHERE key = 108`)
	if _, open := compareRows(whole, read(t, s)).sort(volatileRows); len(open) != 2 {
		t.Errorf("other words are one row lost and one gained: %v", open)
	}
}

func TestAMarkMustFindItsOwnArtifactInItsText(t *testing.T) {
	for name, c := range map[string]struct {
		answer string
		ok     bool
	}{
		"found":         {`{"items":[{"id":"t_1","found":{"in":"text"}}]}`, true},
		"nothing":       {`{"items":[]}`, false},
		"two":           {`{"items":[{"id":"t_1","found":{"in":"text"}},{"id":"t_2","found":{"in":"text"}}]}`, false},
		"another one":   {`{"items":[{"id":"t_2","found":{"in":"text"}}]}`, false},
		"in the title":  {`{"items":[{"id":"t_1"}]}`, false},
		"still reading": {`{"items":[{"id":"t_1","found":{"in":"text"}}],"still_reading":true}`, false},
	} {
		rep := newReport(io.Discard)
		r := run{client: newClient("https://example.test", rep, "v0.3.7")}
		r.http.Transport = standIn(func(*http.Request) string { return c.answer })
		r.findsMarks(t.Context(), []mark{{who: &person{}, artifact: "t_1", word: markOf(1)}}, "now")
		if ok := len(rep.problems) == 0; ok != c.ok {
			t.Errorf("%s: no problem %t, want %t: %q", name, ok, c.ok, rep.problems)
		}
	}
}

func TestMarksAreOfWhatASearchCanFind(t *testing.T) {
	browser, phone := &person{}, &person{refresh: "key"}
	var r run
	for i := range 50 * 10 {
		r.remember(browser, "t", i)
		r.remember(phone, "t", i)
	}
	if len(r.marks) < 20 {
		t.Fatalf("only %d marks", len(r.marks))
	}
	for _, m := range r.marks {
		if m.who != browser {
			t.Fatal("a phone app renews its key while the rehearsal runs")
		}
		if strings.Contains(m.word, " ") || m.word == "" {
			t.Fatalf("%q is no single word", m.word)
		}
	}
	if !strings.Contains(text(17), markOf(17)) {
		t.Error("the text has no mark")
	}
}

func TestSpreadTakesFromTheWholeList(t *testing.T) {
	if got := spread([]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, 5); !slices.Equal(got, []int{0, 2, 4, 6, 8}) {
		t.Error(got)
	}
	if got := spread([]int{1, 2}, 5); !slices.Equal(got, []int{1, 2}) {
		t.Error(got)
	}
}

func TestPagesOfASearchAreOneList(t *testing.T) {
	got := string(mergePages([][]byte{[]byte(`{"as_of":1,"items":[{"id":"a"}],"next":"x"}`), []byte(`{"items":[{"id":"b"}]}`)}))
	if want := `{"as_of":1,"items":[{"id":"a"},{"id":"b"}]}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got := string(mergePages([][]byte{[]byte(`{"items":null}`)})); got != `{"items":[]}` {
		t.Errorf("a search that finds nothing is an empty list, not %s", got)
	}
	if got := string(mergePages(nil)); got != `{"items":[]}` {
		t.Errorf("a search without an answer is %s", got)
	}
}

func TestASearchMayOnlyFindMoreAndMustSayWhere(t *testing.T) {
	const asked = "mai /library?q=%E3%83%AA%E3%83%AA every page"
	page := func(matching int, items string) map[string][]byte {
		return map[string][]byte{asked: fmt.Appendf(nil, `{"items":[%s],"counts":{"matching":%d}}`, items, matching)}
	}
	const had = `{"id":"t_1","title":"リリ"}`
	for name, c := range map[string]struct {
		now      map[string][]byte
		release  string
		problems int
	}{
		"in the text":             {page(2, had+`,{"id":"t_2","title":"b","found":{"in":"text"}}`), "v0.3.7", 0},
		"in the title":            {page(2, had+`,{"id":"t_2","title":"日本語のリリース"}`), "v0.3.7", 0},
		"it does not say where":   {page(2, had+`,{"id":"t_2","title":"b"}`), "v0.3.7", 1},
		"one is gone":             {page(1, ``), "v0.3.7", 1},
		"it counts fewer":         {page(0, had), "v0.3.7", 1},
		"after the release of it": {page(2, had+`,{"id":"t_2","title":"b","found":{"in":"text"}}`), "v0.3.8", 2},
	} {
		if _, open := compareAnswers(page(1, had), c.now).sort(from(c.release, answerRules)); len(open) != c.problems {
			t.Errorf("%s: problems %v, want %d", name, open, c.problems)
		}
	}
}

func TestRoomIsTheDatabaseWithItsLog(t *testing.T) {
	s := reading(t)
	before, _, err := s.room(t.Context())
	if err != nil || before == 0 {
		t.Fatal(before, err)
	}
	if err := os.WriteFile(s.file()+"-wal", make([]byte, 1000), 0o600); err != nil {
		t.Fatal(err)
	}
	if now, _, err := s.room(t.Context()); now != before+1000 || err != nil {
		t.Errorf("%d and 1000 more is %d, %v", before, now, err)
	}
}

func TestAKilledSendIsLeftNotConfirmed(t *testing.T) {
	s, err := newSite(t.Context(), t.TempDir(), "sends", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(s.data(), 0o700); err != nil {
		t.Fatal(err)
	}
	must(t, s, `CREATE TABLE copies (id TEXT)`, `INSERT INTO copies VALUES ('c1'), ('c2'), ('c3')`,
		`CREATE TABLE sent_copies (id TEXT, remote_id TEXT, link TEXT)`, `INSERT INTO sent_copies VALUES ('s1', 'c1', 'x'), ('s2', 'c2', 'x'), ('s3', 'c3', 'x')`)
	must(t, s, forgetAnswers([]lostAnswer{{publicLink: publicLink{id: "s1"}, arrived: true}, {publicLink: publicLink{id: "s2"}}})...)
	db, err := s.open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	list := func(q string) string {
		out, err := column(t.Context(), db, q)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(out, " ")
	}
	if got := list(`SELECT id FROM copies ORDER BY id`); got != "c1 c3" {
		t.Errorf("pages there: %s", got)
	}
	if got := list(`SELECT id FROM sent_copies WHERE remote_id = '' AND link = '' ORDER BY id`); got != "s1 s2" {
		t.Errorf("not confirmed: %s", got)
	}
}
