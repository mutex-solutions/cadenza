package sharing

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Telling people about a public page. Only the contract is here so far: both
// calls check what they are asked and answer with an empty state, and nobody
// is told. No app offers it before the server names spec.FeatureGive.

// TellPage tells one person about a public page of the owner's.
func (s *Service) TellPage(ctx context.Context, owner kernel.OwnerID, id, to string) (PageTold, error) {
	if _, err := s.page(ctx, owner, id); err != nil {
		return PageTold{}, err
	}
	return s.told(to)
}

// ReceiveTell tells one person here about a public copy k made.
func (s *Service) ReceiveTell(ctx context.Context, k *sharingdomain.HostKey, id, to string) (PageTold, error) {
	if err := s.checkActive(k.Owner); err != nil {
		return PageTold{}, err
	}
	c, err := s.keyCopy(ctx, s.d.Store, k, id)
	if err != nil {
		return PageTold{}, err
	}
	if c.Audience != sharingdomain.AudiencePublic {
		return PageTold{}, kernel.Invalid("people are told about a public copy only")
	}
	return s.told(to)
}

func (s *Service) told(to string) (PageTold, error) {
	if to = strings.TrimSpace(to); to == "" {
		return PageTold{}, kernel.Invalid("say who to tell").WithFix("give an email or a @handle")
	}
	return PageTold{To: to, NoMail: s.d.Mailer == nil}, nil
}
