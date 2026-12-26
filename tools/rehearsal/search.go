package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"
)

// Search looks inside artifacts from v0.3.8 on. The server reads the ones
// that were there before while it runs, so the upgrade goes on after the
// first healthy answer. What is tried while it does is in searchtrials.go.

const (
	// searchRead names the artifacts that are read, searchParts holds their words.
	searchRead  = "search_read"
	searchParts = "search_parts"
	// readLimit is how long reading all of them may take on a busy computer.
	readLimit = 10 * time.Minute
	// looked is how many texts are searched for at the end.
	looked = 150
)

// mark is a word that stands in the text of one artifact and nowhere else.
type mark struct {
	who      *person
	artifact string
	word     string
	canvas   bool
}

func markOf(i int) string { return fmt.Sprintf("mốc%dx", i) }

// remember keeps the mark of an artifact whose newest version has its text,
// unless it was archived or deleted: a search leaves those out. It keeps
// those of people in a browser: a phone app renews its key on the way.
func (r *run) remember(who *person, id string, i int) {
	canvas := i/5%10 < 2
	inText := canvas || i/5%10 > 2 && i%4 == 2
	if n := i / 5; !inText || n%9 == 0 || n%41 == 1 || who.refresh != "" {
		return
	}
	filling.Lock()
	defer filling.Unlock()
	r.marks = append(r.marks, mark{who: who, artifact: id, word: markOf(i), canvas: canvas})
}

// found is what a search for one mark says.
type found struct {
	ids     []string
	in      string // where in the first one
	reading bool   // the server says that it still reads older artifacts
}

func (r *run) search(ctx context.Context, who *person, words string) found {
	out := r.do(ctx, who.token, "GET", "/library?limit=5&q="+url.QueryEscape(words), nil)
	f := found{reading: out["still_reading"] == true}
	for i, it := range out.list("items") {
		f.ids = append(f.ids, it.str("id"))
		if i == 0 {
			f.in = it.sub("found").str("in")
		}
	}
	return f
}

// findsMarks searches for words that are only inside artifacts: each must
// find its own artifact and no other.
func (r *run) findsMarks(ctx context.Context, marks []mark, when string) {
	some := spread(marks, looked)
	good := make([]bool, len(some))
	each(len(some), func(i int) {
		f := r.search(ctx, some[i].who, some[i].word)
		good[i] = slices.Equal(f.ids, []string{some[i].artifact}) && f.in == "text" && !f.reading
	})
	n := len(slices.DeleteFunc(good, func(g bool) bool { return !g }))
	r.report.check(len(some) > 0 && n == len(some), "%s: %d of %d words that are only in a text find their artifact and no other", when, n, len(some))
}

// spread takes n of a list, from its whole length.
func spread[T any](list []T, n int) []T {
	if len(list) <= n {
		return slices.Clone(list)
	}
	out := make([]T, n)
	for i := range out {
		out[i] = list[i*len(list)/n]
	}
	return out
}

// progress watches how far a server is with reading.
type progress struct {
	db *sql.DB
}

func (s site) progress() (progress, error) {
	db, err := s.open()
	return progress{db}, err
}

// read is how many artifacts are read, and how many are not.
func (p progress) read(ctx context.Context) (done, left int, err error) {
	err = p.db.QueryRowContext(ctx, `SELECT count(r.thread_id), count(*) - count(r.thread_id) FROM threads t LEFT JOIN `+searchRead+` r ON r.thread_id = t.id`).Scan(&done, &left)
	return done, left, err
}

// until waits until enough are read; enough gets both numbers.
func (p progress) until(ctx context.Context, srv *server, enough func(done, left int) bool) error {
	ctx, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()
	for {
		done, left, err := p.read(ctx)
		if err != nil || enough(done, left) {
			return err
		}
		select {
		case <-srv.done:
			return fmt.Errorf("the server ended by itself (%w): %s", srv.err, srv.tail())
		case <-ctx.Done():
			return fmt.Errorf("only %d artifacts were read in time, %d are left: %s", done, left, srv.tail())
		case <-time.After(poll):
		}
	}
}

// allRead waits until search looks inside every artifact and no artifact waits
// for its row of the index to be written again. A server from before v0.3.8
// has nothing to read.
func (r *run) allRead(ctx context.Context, s site, srv *server) error {
	p, err := s.progress()
	if err != nil {
		return err
	}
	defer p.db.Close()
	names, err := tableNames(ctx, p.db, s.engine())
	if err != nil || !slices.Contains(names, searchRead) {
		return err
	}
	var failed error
	err = p.until(ctx, srv, func(_, left int) bool {
		var waiting int
		failed = p.db.QueryRowContext(ctx, `SELECT count(*) FROM `+searchRead+` WHERE thread_id LIKE 'waiting:%'`).Scan(&waiting)
		return failed != nil || left+waiting == 0
	})
	return errors.Join(err, failed)
}

// unread are artifacts whose text is not read yet, the last in line first.
func (p progress) unread(ctx context.Context) ([]string, error) {
	return column(ctx, p.db, `SELECT t.id FROM threads t WHERE NOT EXISTS (SELECT 1 FROM `+searchRead+` r WHERE r.thread_id = t.id) ORDER BY t.updated_at, t.id`)
}

// mergePages makes one list of a search's pages: one more result would move
// others to the next page.
func mergePages(pages [][]byte) []byte {
	all := obj{}
	items := []any{}
	for i, p := range pages {
		var page obj
		if json.Unmarshal(p, &page) != nil {
			return p
		}
		if i == 0 {
			all = page
		}
		more, _ := page["items"].([]any)
		items = append(items, more...)
	}
	delete(all, "next")
	all["items"] = items
	return []byte(show(all))
}

var errAllRead = errors.New("everything was read already")
