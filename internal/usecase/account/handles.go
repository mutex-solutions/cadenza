package account

import (
	"context"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// RemoveHandle takes a handle away from another account: nobody can have it
// here again, and the person gets another. They are told by email when the
// server sends any, and in Settings.
func (s *Service) RemoveHandle(ctx context.Context, actor, id kernel.OwnerID, handle string) error {
	handle = strings.TrimPrefix(strings.TrimSpace(handle), "@")
	email := ""
	err := s.changeOther(ctx, actor, id, func(r Repo, _, target *Account) error {
		email = target.Email
		took, err := r.TakeHandle(ctx, id, handle, s.d.Clock.Now())
		if err != nil {
			return err
		}
		if !took {
			return kernel.Conflict("this person isn't @%s any more", handle).WithFix("look at the list again")
		}
		return s.log(ctx, r, actor, "handle-remove", string(id), "@"+handle)
	})
	if err != nil || email == "" {
		return err
	}
	s.mail(ctx, handleMail(email, handle, s.d.Config.PublicURL))
	return nil
}

func handleMail(to, handle, url string) Mail {
	return Mail{To: to, Subject: "Your @name on Cadenza was taken away", Text: fmt.Sprintf(
		"An admin took @%s away from you on %s. Nobody can have it there again.\n\n"+
			"You have another @name now. See it, or choose one yourself, in Settings, People.\n", handle, url)}
}

// OnHandleImported sets what offers somebody the handle an export says they
// had on the server it came from.
func (s *Service) OnHandleImported(f func(ctx context.Context, id kernel.OwnerID, handle string) error) {
	s.onHandle = f
}
