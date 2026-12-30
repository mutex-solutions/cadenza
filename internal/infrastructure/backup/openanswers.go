package backup

import (
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// LibraryChange is a copy or a page that is in somebody's library again, or
// waits for their answer, although it wasn't when the list was saved.
type LibraryChange struct {
	ID     string `json:"id"`
	Person string `json:"person"`
	State  string `json:"state"` // where it stood then
}

// StopChanges count the addresses whose wish about invitations the backup
// doesn't know.
type StopChanges struct {
	StoppedAgain int `json:"stopped_again,omitempty"`
	AllowedAgain int `json:"allowed_again,omitempty"`
}

// firstAccessKinds are what the lists from before v0.3.26 cover; they don't
// say so themselves.
var firstAccessKinds = []string{"sign_ins", "local_devices", "local_sessions", "machines", "agent_sessions", "passkeys", "recovery_codes",
	"owner_password", "refresh_tokens", "host_keys"}

// covers is whether f knows about a kind of access: what a list never looked
// at is not closed for missing in it.
func (f openFile) covers(kind string) bool {
	kinds := f.Kinds
	if kinds == nil {
		kinds = firstAccessKinds
	}
	return slices.Contains(kinds, kind)
}

// saveAnswers keeps who doesn't have a copy any more, not who has it.
func (f *openFile) saveAnswers(open sqlstore.OpenThings) {
	f.Kinds, f.Stops, f.Answers = sqlstore.AccessKinds(), append([]sqlstore.InviteStop{}, open.Stops...), []sqlstore.CopyAnswer{}
	for _, a := range open.Answers {
		if !a.Seen() {
			f.Answers = append(f.Answers, a)
		}
	}
}

func (f openFile) compareAnswers(open sqlstore.OpenThings, closed *sqlstore.OpenThings, out *Reopened) {
	out.Library = []LibraryChange{}
	if f.Stops == nil || f.Answers == nil {
		out.Warning += " This list cannot check invitations, who stopped them, or what people took out of their library. Use a new list from the later database."
		return
	}
	f.compareStops(open, closed, out)
	type key struct {
		copy, person string
		page         bool
	}
	restored := make(map[key]sqlstore.CopyAnswer, len(open.Answers))
	for _, a := range open.Answers {
		restored[key{a.Copy, a.Person, a.Page}] = a
	}
	since := f.SavedAt.UnixMilli()
	for _, was := range f.Answers {
		is, there := restored[key{was.Copy, was.Person, was.Page}]
		// The sender's taking it back also rules out the link and Undo.
		forGood := was.State == sharingdomain.ShareTakenOut
		if there {
			if is.Updated > since || !is.Seen() && (!forGood || is.State == was.State) {
				continue
			}
		} else if !forGood || was.Page || !holds(open, was) {
			continue
		}
		closed.Answers = append(closed.Answers, was)
		out.Library = append(out.Library, LibraryChange{ID: was.Copy, Person: was.Person, State: was.State})
	}
}

// holds is whether the restored server has both the copy and the person.
func holds(open sqlstore.OpenThings, a sqlstore.CopyAnswer) bool {
	return slices.ContainsFunc(open.Links, func(l sqlstore.OpenLink) bool { return l.ID == a.Copy }) &&
		slices.ContainsFunc(open.Accounts, func(p sqlstore.OpenAccount) bool { return p.ID == a.Person })
}

// compareStops brings the stops back to what they were when f was saved, once
// for each list: whoever allows invitations after that is not stopped again by
// closing with it once more.
func (f openFile) compareStops(open sqlstore.OpenThings, closed *sqlstore.OpenThings, out *Reopened) {
	if open.StopsClosedFor == f.checksum {
		return
	}
	closed.StopsClosedFor = f.checksum
	among := func(list []sqlstore.InviteStop, s sqlstore.InviteStop) bool {
		return slices.ContainsFunc(list, func(o sqlstore.InviteStop) bool { return o.Email == s.Email })
	}
	for _, s := range f.Stops {
		if !among(open.Stops, s) {
			closed.Stops = append(closed.Stops, s)
			out.InviteStops.StoppedAgain++
		}
	}
	for _, s := range open.Stops {
		if s.At <= f.SavedAt.UnixMilli() && !among(f.Stops, s) {
			s.Lift = true
			closed.Stops = append(closed.Stops, s)
			out.InviteStops.AllowedAgain++
		}
	}
}
