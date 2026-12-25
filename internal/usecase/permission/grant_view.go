package permission

import (
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func grantView(g permissiondomain.Grant) GrantView {
	return GrantView{ID: g.ID, ArtifactID: g.ArtifactID, Scope: g.Scope, SubjectID: g.SubjectID, Origin: g.Origin,
		RequestID: g.RequestID, ReplyID: g.ReplyID, CreatedAt: kernel.Millis(g.CreatedAt), CanEdit: g.CanEdit}
}
