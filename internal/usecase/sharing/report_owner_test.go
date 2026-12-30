package sharing

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type reportCopies struct{ Store }

func (reportCopies) GetCopyBySlug(_ context.Context, slug string) (*Copy, error) {
	if slug == "public" {
		return &Copy{Audience: sharingdomain.AudiencePublic, Owner: "ana"}, nil
	}
	return nil, noSuchPage()
}
func (reportCopies) GetCopyByToken(_ context.Context, hash string) (*Copy, error) {
	if hash == kernel.HashSecret("shared") {
		return &Copy{Audience: sharingdomain.AudienceLink, Owner: "bao"}, nil
	}
	return nil, noSuchPage()
}
func TestOfflinePageOwnerMatchesTheSharedAddress(t *testing.T) {
	s := &Service{d: Deps{Store: reportCopies{}}}
	for path, want := range map[string]kernel.OwnerID{"/s/shared": "bao", "/s/public": "", "/s/unknown": "", "/p/public": "ana"} {
		owner, err := s.PageOwner(t.Context(), path)
		if owner != want || want == "" && !kernel.Is(err, kernel.KindNotFound) || want != "" && err != nil {
			t.Errorf("%s: %q, %v", path, owner, err)
		}
	}
}
