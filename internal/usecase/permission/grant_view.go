package permission

import (
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func grantView(g permissiondomain.Grant) GrantView {
	return GrantView{ID: g.ID, ArtifactID: g.ArtifactID, Scope: g.Scope, SubjectID: g.SubjectID, Origin: g.Origin,
		RequestID: g.RequestID, ReplyID: g.ReplyID, CreatedAt: kernel.Millis(g.CreatedAt), CanEdit: g.CanEdit}
}

func wireGrants(gs []permissiondomain.Grant) []GrantView {
	out := make([]GrantView, 0, len(gs))
	for _, g := range gs {
		out = append(out, grantView(g))
	}
	return out
}
