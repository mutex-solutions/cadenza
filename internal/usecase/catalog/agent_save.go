package catalog

import (
	"context"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// MakeAsAgent is Make for an agent's session. It stores nothing once the
// session has ended.
func (s *Service) MakeAsAgent(ctx context.Context, owner kernel.OwnerID, session string, raw json.RawMessage) (MakeTemplateOutput, error) {
	held := func(ctx context.Context, owner kernel.OwnerID, store func(catalogdomain.Writer) error) error {
		return s.repo.Change(ctx, owner, func(w catalogdomain.Writer) error {
			live, err := w.SubjectLive(ctx, owner, permissiondomain.ScopeSession, session)
			if err != nil {
				return err
			}
			if !live {
				return permission.SessionEnded()
			}
			return store(w)
		})
	}
	return s.save(ctx, held, owner, catalogdomain.SourceAgent, raw, saveOverrides{})
}
