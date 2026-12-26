package backup

import (
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// ShareChange tells the operator which owner to notify and what to say.
// Neither the address nor its mark belongs in the report.
type ShareChange struct {
	Owner    string `json:"owner"`
	Artifact string `json:"artifact"`
	Person   string `json:"person,omitempty"`
	Link     string `json:"link,omitempty"`
	Role     string `json:"role,omitempty"`
	Ends     int64  `json:"ends,omitempty"`
	Notice   string `json:"notice"`
}

func notice(s sqlstore.OpenShare, text string) ShareChange {
	c := ShareChange{Owner: s.Owner, Artifact: s.Artifact, Person: s.Person, Link: s.Link, Notice: text}
	if !s.Remove && s.State != librarydomain.ShareRemoved {
		c.Role, c.Ends = s.Role, s.Ends
	}
	return c
}

func ended(s sqlstore.OpenShare, at int64) bool { return s.Ends != 0 && s.Ends <= at }

// A renewed address is two things: an old link to close, and a new one
// the backup cannot bring back. Never infer membership from a link.
type shareKey struct{ owner, artifact, person, link, mark string }

func keyOf(s sqlstore.OpenShare) shareKey {
	return shareKey{s.Owner, s.Artifact, s.Person, s.Link, s.Mark}
}

func openShare(s sqlstore.OpenShare, at int64) bool {
	return !ended(s, at) && (s.Link != "" || s.State == librarydomain.ShareIn || s.State == librarydomain.ShareInvited)
}

func viewLimit(s sqlstore.OpenShare) bool { return s.OwnerSet && s.Role == librarydomain.RoleView }

// These limits apply even when the person first joined after the backup.
func (f openFile) limits() []sqlstore.OpenShare {
	var limits []sqlstore.OpenShare
	for _, s := range f.Shares {
		if s.Person != "" && (s.State == librarydomain.ShareRemoved || viewLimit(s)) {
			limits = append(limits, s)
		}
	}
	return limits
}

func lostAcceptance(invite, member sqlstore.OpenShare) bool {
	return invite.State == librarydomain.ShareInvited && member.State == librarydomain.ShareIn
}

func (f openFile) compareShares(restored []sqlstore.OpenShare, out *Reopened) []sqlstore.OpenShare {
	out.Shares, out.MissingShares = []ShareChange{}, []ShareChange{}
	if f.Shares == nil {
		out.Warning = "This list cannot check or close access to shared artifacts. Check people, invitations and share links by hand before starting the server."
		return nil
	}
	saved := make(map[shareKey]sqlstore.OpenShare, len(f.Shares))
	for _, s := range f.Shares {
		saved[keyOf(s)] = s
	}
	var changes []sqlstore.OpenShare
	since := f.SavedAt.UnixMilli()
	for _, s := range restored {
		key := keyOf(s)
		was, listed := saved[key]
		active := openShare(s, since)
		if active {
			delete(saved, key)
		}
		if s.Created > since || s.Link != "" && !active {
			continue
		}
		if active && lostAcceptance(s, was) {
			out.MissingShares = append(out.MissingShares, notice(was, "The invitation is still pending. This person must accept again."))
		}
		if text := restrictShare(&s, was, listed, active); text != "" {
			changes = append(changes, s)
			out.Shares = append(out.Shares, notice(s, text))
		}
	}
	for _, s := range f.Shares {
		if _, missing := saved[keyOf(s)]; missing && openShare(s, since) {
			out.MissingShares = append(out.MissingShares, notice(s, "This access is missing from the backup. Share again if you still want to give it."))
		}
	}
	return changes
}

// Only take access away. Leaving keeps the right to accept a link again;
// removal by the owner rules it out, even through a different link.
func restrictShare(s *sqlstore.OpenShare, was sqlstore.OpenShare, listed, active bool) string {
	if s.Link != "" {
		if !listed || was.UsedBy != "" && was.UsedBy != s.UsedBy {
			s.Remove = true
			return "This share link stops working. People who already joined are checked separately."
		}
		return narrowShare(s, was)
	}
	return restrictPerson(s, was, active)
}

func restrictPerson(s *sqlstore.OpenShare, was sqlstore.OpenShare, active bool) string {
	if s.State == librarydomain.ShareRemoved {
		return ""
	}
	if was.State == librarydomain.ShareRemoved || active && (was.State == "" || lostAcceptance(was, *s)) {
		s.Remove, s.State = active, librarydomain.ShareRemoved
		return "This person is removed and needs a new invitation from you to open the artifact."
	}
	if !active {
		if !viewLimit(was) {
			return ""
		}
		if s.Absent {
			// A former member is a known contact. An invitation alone
			// must not make the two people known to one another.
			s.State = librarydomain.ShareDeclined
			if was.State == librarydomain.ShareIn || was.State == librarydomain.ShareLeft {
				s.State = librarydomain.ShareLeft
			}
		}
		return narrowRole(s, was)
	}
	if was.State == librarydomain.ShareLeft {
		s.Remove, s.State = true, librarydomain.ShareLeft
		text := "This person left. They can accept an open link again."
		if role := narrowRole(s, was); role != "" {
			text += " " + role
		}
		return text
	}
	return narrowShare(s, was)
}

func narrowRole(s *sqlstore.OpenShare, was sqlstore.OpenShare) string {
	if was.Role == librarydomain.RoleView && (s.Role == librarydomain.RoleEdit || was.OwnerSet && !s.OwnerSet) {
		s.Role, s.OwnerSet = librarydomain.RoleView, s.Person != ""
		return "The role goes back to Can view."
	}
	return ""
}

func narrowShare(s *sqlstore.OpenShare, was sqlstore.OpenShare) string {
	text := narrowRole(s, was)
	if was.Ends != 0 && (s.Ends == 0 || was.Ends < s.Ends) {
		s.Ends = was.Ends
		if text != "" {
			text += " "
		}
		text += "The earlier end date applies."
	}
	return text
}

func (f *openFile) saveShares(shares []sqlstore.OpenShare) (links int) {
	f.Shares = shares[:0]
	for _, s := range shares {
		if ended(s, f.SavedAt.UnixMilli()) || s.State == librarydomain.ShareDeclined {
			if !viewLimit(s) {
				continue
			}
			// Keep the limit, not the invitation or how the person answered.
			s.State, s.Ends = "", 0
		}
		f.Shares = append(f.Shares, s)
		if s.Link != "" && s.UsedBy == "" {
			links++
		}
	}
	return links
}
