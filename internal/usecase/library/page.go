package library

import (
	"context"
	"encoding/base64"
	"slices"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
)

// Limits on a library page and its search.
const (
	PageSize     = 50
	MaxPageSize  = 200
	MaxWords     = 8
	MaxWordRunes = searchtext.MaxWordRunes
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
	Agent     string   // an agent's id: its own work, never the owner's or a copy
	Also      []string // spec.AlsoOnlyYou, spec.AlsoPublic, spec.AlsoReadable, spec.AlsoApproved, spec.AlsoArchived; all must hold
	// Words are the search terms, as SearchWords splits them; every one
	// must match the title, a block name, the agent, the machine or the repo.
	Words []string
	// Places are, per word, the machines, agents and repos whose names it
	// matches (Places.Match); without them words match text only.
	Places   []librarydomain.PlaceMatch
	Archived bool // include archived artifacts
	// Originals also lists other people's artifacts that the owner of the
	// library may open; SharedPlaces are Places for those: agents only.
	Originals    bool
	SharedPlaces []librarydomain.PlaceMatch
	// Now (unix milliseconds) is when the library is read: access requests
	// that ran out by then no longer need the owner.
	Now int64
	// Received, when set, carries what the first page counted of the
	// copies sent to the owner over to the counts, which then don't go
	// through them again.
	Received *ReceivedCount
}

// ReceivedCount counts the copies the owner accepted, and those a search
// matched. Known is whether a page has counted them.
type ReceivedCount struct {
	Total, Matching int
	Known           bool
	// PageRead, when set, is closed once the page is read: counts read at the
	// same time wait for it before they look at the rest.
	PageRead <-chan struct{}
}

// Wait returns what the page counted, and false when it counted nothing.
func (r *ReceivedCount) Wait(ctx context.Context) (ReceivedCount, bool, error) {
	if r == nil {
		return ReceivedCount{}, false, nil
	}
	if r.PageRead != nil {
		select {
		case <-r.PageRead:
		case <-ctx.Done():
			return ReceivedCount{}, false, ctx.Err()
		}
	}
	return ReceivedCount{Total: r.Total, Matching: r.Matching, Known: r.Known}, r.Known, nil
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
	// QuestionPosts are how many of the artifact's posts are only a question.
	QuestionPosts  int
	Repo           string
	Starred        bool
	NeedsYou       bool
	ReviewMentions bool
	// SharedSlug is the slug of an accepted copy; the service builds its link.
	SharedSlug string
	// SharedPicture is the first attachment of a received drawing, for the thumbnail only.
	SharedPicture *media.FileRef
	// Role and From are set for somebody else's artifact: what the owner of
	// the library may do with it, and whose it is, as Owner says too. A copy
	// has only From: who sent it.
	Role string
	From *SharedBy
}

// original reports whether the row is somebody else's artifact itself.
func (r PageRow) original() bool { return r.Role != "" }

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
	}{{"q", q.Q, kernel.MaxParamBytes}, {"machine", q.Machine, kernel.MaxIDBytes}, {"session", q.Session, kernel.MaxIDBytes}, {"agent", q.Agent, kernel.MaxIDBytes}} {
		if err := kernel.CheckText(c.field, c.v, c.max); err != nil {
			return Filter{}, err
		}
	}
	f := Filter{NeedsYou: q.NeedsYou, Starred: q.Starred, MachineID: q.Machine, SessionID: q.Session, Agent: q.Agent,
		Archived: q.Archived, Originals: q.Originals, Words: SearchWords(q.Q)}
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
		case librarydomain.AlsoOnlyYou, librarydomain.AlsoPublic, librarydomain.AlsoReadable, librarydomain.AlsoApproved, librarydomain.AlsoArchived:
			if !contains(f.Also, a) {
				f.Also = append(f.Also, a)
			}
			// Archived only: the archived rows have to be read at all.
			f.Archived = f.Archived || a == librarydomain.AlsoArchived
		default:
			return Filter{}, kernel.Invalid("unknown also %q", a).
				WithFix("use a comma-separated list of %s, %s, %s, %s and %s", librarydomain.AlsoOnlyYou, librarydomain.AlsoPublic, librarydomain.AlsoReadable, librarydomain.AlsoApproved, librarydomain.AlsoArchived)
		}
	}
	return f, nil
}

// SearchWords splits a search into words as the search index splits text
// (searchtext). At most MaxWords are kept; a word longer than MaxWordRunes is
// cut, which still matches as a prefix. A search with nothing the index holds
// ("%") is looked for in names as it is; it must not count as no search.
func SearchWords(q string) []string {
	words := searchtext.Words(q)
	if len(words) == 0 {
		words = append(words, strings.Fields(searchtext.Lower(q))...)
	}
	return words[:min(len(words), MaxWords)]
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

// foundOrder is which kind of place a row names when several match equally.
var foundOrder = map[string]int{librarydomain.FoundText: 0, librarydomain.FoundQuestion: 1, librarydomain.FoundAnswer: 2, librarydomain.FoundReply: 3}

// PickFound chooses the place a row names for a search. Words the title
// shows are set aside: when it shows them all there is nothing to say. Of
// the rest, the place with the most words wins, then the kind (text first),
// then the reading order. Nil when no place has a word the title lacks.
// A long place comes as several parts, which count as one.
func PickFound(title string, words []string, parts []FoundPart) *Found {
	shown := searchtext.Index(title)
	left := make([]bool, len(words))
	some := false
	for i, w := range words {
		left[i] = !searchtext.Has(shown, w)
		some = some || left[i]
	}
	if !some {
		return nil
	}
	var best *FoundPart
	most := 0
	places := wholePlaces(parts)
	for i := range places {
		p := &places[i]
		n := 0
		for j, m := range p.Matches {
			if m && j < len(left) && left[j] {
				n++
			}
		}
		if n > most || (n == most && n > 0 && foundOrder[p.Kind] < foundOrder[best.Kind]) {
			best, most = p, n
		}
	}
	if best == nil {
		return nil
	}
	f := &Found{In: best.Kind, Page: best.PageID, PageTitle: best.PageTitle}
	if best.Kind == librarydomain.FoundText {
		f.Post = best.Ref
	}
	return f
}

// wholePlaces joins the parts of the same place, in the order places first
// appear.
func wholePlaces(parts []FoundPart) []FoundPart {
	type key struct{ kind, ref, page, title string }
	at := make(map[key]int, len(parts))
	out := make([]FoundPart, 0, len(parts))
	for _, p := range parts {
		k := key{p.Kind, p.Ref, p.PageID, p.PageTitle}
		i, seen := at[k]
		if !seen {
			at[k] = len(out)
			p.Matches = slices.Clone(p.Matches)
			out = append(out, p)
			continue
		}
		for j, m := range p.Matches {
			out[i].Matches[j] = out[i].Matches[j] || m
		}
	}
	return out
}
