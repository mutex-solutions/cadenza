package library

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

func TestDrawingEditabilityInAnotherSession(t *testing.T) {
	a := permissiondomain.Artifact{ID: "t_map", Author: permissiondomain.AuthorOwner}
	left := LeftUnread{Waiting: []LeftReply{{For: LeftSession{ID: "first"}, Kind: librarydomain.KindDrawing, Artifact: a}}}
	items := heldElsewhere(Actor{SessionID: "next"}, workplace{}, left)
	if len(items) != 1 || !items[0].Artifact.Editable {
		t.Error("drawing not eligible for edit permission")
	}
}
