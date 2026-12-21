package library

import (
	"encoding/base64"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Limits on a library page and its search.
const (
	PageSize     = 50
	MaxPageSize  = 200
	MaxWords     = 8
	MaxWordRunes = 64
)

// Filter is what the owner narrowed the library to: the filter line
// and the search box. The zero value is the whole library without archived
// artifacts.
type Filter struct {
	NeedsYou  bool
	Starred   bool
	Who       string // "" (all), spec.WhoYours, spec.WhoAgents or spec.WhoShared
	MachineID string
	SessionID string
	Also      []string // spec.AlsoPublic, spec.AlsoReadable, spec.AlsoApproved, spec.AlsoArchived; all must hold
	// Words are the search terms, lowercased letters and digits; every one
	// must match the title, a block name, the agent, the machine or the repo.
	Words []string
	// Places are, per word, the machines, agents and repos whose names it
	// matches (Places.Match); without them words match text only.
	Places   []librarydomain.PlaceMatch
	Archived bool // include archived artifacts
	// Now (unix milliseconds) is when the library is read: access requests
	// that ran out by then no longer need the owner.
	Now int64
}

// Cursor is where a page ends: the last row's change time and id. The next
// page starts strictly after it in the order newest change first, id last.
type Cursor struct {
	UpdatedAt int64 // unix milliseconds
	ID        string
}

// PageQuery is one page of the library.
type PageQuery struct {
	Filter Filter
	After  *Cursor // nil for the first page
	Limit  int
}

// PageRow is one artifact as a library page lists it.
type PageRow struct {
	ThreadRow
	// ClientName is the name of the thread's client, while the store knows it.
	ClientName string
	// QuestionPosts are how many of the artifact's posts are only a question.
	QuestionPosts int
	Repo          string
	Starred       bool
	NeedsYou      bool
	// SharedSlug is the slug of an accepted copy; the service builds its link.
	SharedSlug string
}

// CountRow is the library counted per machine, client and author, as the
// store returns it: every count in the page header comes from these rows.
type CountRow struct {
	MachineID        string
	MachineName      string
	PairedAt         int64  // when the machine was paired, for the group order
	ClientName       string // the owner's phone or browser; "" when unknown
	Author           string
	Total            int // artifacts, ignoring the filter
	NeedsYou         int // of Total
	Starred          int // of Total
	Matching         int // artifacts the filter and search match
	MatchingNeedsYou int // of Matching
}

// ParseFilter checks the owner's query and turns it into a Filter.
func ParseFilter(q Query) (Filter, error) {
	for _, c := range []struct {
		field, v string
		max      int
	}{{"q", q.Q, kernel.MaxParamBytes}, {"machine", q.Machine, kernel.MaxIDBytes}, {"session", q.Session, kernel.MaxIDBytes}} {
		if err := kernel.CheckText(c.field, c.v, c.max); err != nil {
			return Filter{}, err
		}
	}
	f := Filter{NeedsYou: q.NeedsYou, Starred: q.Starred, MachineID: q.Machine, SessionID: q.Session,
		Archived: q.Archived, Words: SearchWords(q.Q)}
	switch q.Who {
	case "", librarydomain.WhoAll:
	case librarydomain.WhoYours, librarydomain.WhoAgents, librarydomain.WhoShared:
		f.Who = q.Who
	default:
		return Filter{}, kernel.Invalid("unknown who %q", q.Who).
			WithFix("use %s, %s, %s or %s", librarydomain.WhoAll, librarydomain.WhoYours, librarydomain.WhoAgents, librarydomain.WhoShared)
	}
	for _, a := range strings.Split(q.Also, ",") {
		switch a = strings.TrimSpace(a); a {
		case "":
		case librarydomain.AlsoPublic, librarydomain.AlsoReadable, librarydomain.AlsoApproved, librarydomain.AlsoArchived:
			if !contains(f.Also, a) {
				f.Also = append(f.Also, a)
			}
			// Archived only: the archived rows have to be read at all.
			f.Archived = f.Archived || a == librarydomain.AlsoArchived
		default:
			return Filter{}, kernel.Invalid("unknown also %q", a).
				WithFix("use a comma-separated list of %s, %s, %s and %s", librarydomain.AlsoPublic, librarydomain.AlsoReadable, librarydomain.AlsoApproved, librarydomain.AlsoArchived)
		}
	}
	return f, nil
}

// SearchWords splits a search into words the way both search indexes split
// text: runs of letters and digits, lowercased. At most MaxWords words of at
// most MaxWordRunes each are kept; a longer word is cut, which still matches
// as a prefix.
func SearchWords(q string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(q), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if utf8.RuneCountInString(w) > MaxWordRunes {
			w = string([]rune(w)[:MaxWordRunes])
		}
		if !contains(out, w) {
			out = append(out, w)
		}
		if len(out) == MaxWords {
			break
		}
	}
	return out
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// PageLimit returns the page size to use for a requested limit.
func PageLimit(n int) (int, error) {
	switch {
	case n == 0:
		return PageSize, nil
	case n < 0 || n > MaxPageSize:
		return 0, kernel.Invalid("limit must be between 1 and %d", MaxPageSize)
	}
	return n, nil
}

// String encodes the cursor for the wire; it is opaque to clients.
func (c Cursor) String() string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.UpdatedAt, 10) + ":" + c.ID))
}

// ParseCursor decodes a cursor from String. An empty string is the first page.
func ParseCursor(s string) (*Cursor, error) {
	if s == "" {
		return nil, nil
	}
	bad := kernel.Invalid("the cursor is not one this server made").WithFix("start again from the first page, without a cursor")
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, bad
	}
	ts, id, ok := strings.Cut(string(raw), ":")
	if !ok || id == "" || kernel.CheckText("cursor", id, kernel.MaxIDBytes) != nil {
		return nil, bad
	}
	at, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return nil, bad
	}
	return &Cursor{UpdatedAt: at, ID: id}, nil
}
