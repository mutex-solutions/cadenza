package account

import (
	"context"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// maxLogged is the most entries one page of the admins' log has, and what a
// caller that names no limit gets.
const maxLogged = 200

// ActionCursor is the last entry of a page of the admins' log: when it was
// written and its id.
type ActionCursor struct {
	At int64
	ID string
}

// String encodes the cursor; it is opaque to clients.
func (c ActionCursor) String() string {
	return base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, "%d:%s", c.At, c.ID))
}

// parseActionCursor decodes a cursor from String; "" is the first page, nil.
func parseActionCursor(s string) (*ActionCursor, error) {
	if s == "" {
		return nil, nil //nolint:nilnil // no cursor is the first page
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	at, id, _ := strings.Cut(string(raw), ":")
	ms, numErr := strconv.ParseInt(at, 10, 64)
	if err != nil || numErr != nil || !kernel.HasPrefix(id, "al") {
		return nil, kernel.Invalid("the cursor is not one this server made").WithFix("start again from the first page, without a cursor")
	}
	return &ActionCursor{At: ms, ID: id}, nil
}

// AdminLog is one page of what admins did, newest first, with words for ids.
func (s *Service) AdminLog(ctx context.Context, q AdminLogQuery) (AdminLog, error) {
	before, err := parseActionCursor(q.Cursor)
	if err != nil {
		return AdminLog{}, err
	}
	limit := q.Limit
	if limit == 0 {
		limit = maxLogged
	}
	if limit < 0 || limit > maxLogged {
		return AdminLog{}, kernel.Invalid("limit must be between 1 and %d", maxLogged)
	}
	acts, err := s.d.Store.ListActions(ctx, before, limit+1)
	if err != nil {
		return AdminLog{}, err
	}
	var out AdminLog
	if len(acts) > limit {
		acts = acts[:limit]
		last := acts[limit-1]
		out.Next = ActionCursor{At: kernel.Millis(last.At), ID: last.ID}.String()
	}
	out.Items = make([]AdminAction, 0, len(acts))
	for i := range acts {
		a := &acts[i]
		out.Items = append(out.Items, AdminAction{At: kernel.Millis(a.At), Actor: loggedAccount(a.By, string(a.Actor)), Action: a.Action,
			Target: a.target(), Detail: a.Detail})
	}
	return out, nil
}

// target is who or what the entry is about, in words. An invite link stays
// its id, which the list of links shows too.
func (a *Action) target() string {
	switch a.Action {
	case "delete-self":
		return "" // the actor
	case "role", "suspend", "unsuspend", "delete", "quota", "handle-remove":
		return loggedAccount(a.About, a.Target)
	case "invite-revoke":
		if a.InviteEmail == "" {
			return "An invite from a deleted account" // it went with who sent it
		}
		return a.InviteEmail
	}
	if strings.HasPrefix(a.Action, "report-") {
		// Reports of one kind have one title: the end of the id tells which.
		return "Report " + shortID(a.Target)
	}
	return a.Target
}

// loggedAccount names an account, or says that it is deleted: its name went
// with it, and the end of its id tells it from other deleted ones.
func loggedAccount(a *Account, id string) string {
	switch {
	case id == "":
		return ""
	case a == nil:
		return "Deleted account " + shortID(id)
	case a.Label() == id:
		return "Account " + shortID(id)
	}
	return a.Label()
}

// shortID is the end of an id, as the screens show an invite link's.
func shortID(id string) string {
	return id[max(0, len(id)-8):]
}
