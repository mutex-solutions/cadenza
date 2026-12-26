package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestMovedAuthorsForApps(t *testing.T) {
	f := setup(t)
	x, err := f.Library.Resolve(ctx, library.Caller{Account: f.ana}, f.artifact, librarydomain.RoleView)
	must(t, err)
	v := library.ThreadView{Posts: []library.PostView{{AuthorID: library.AnonymousAuthor}}, Replies: []library.ReplyView{{AuthorID: library.AnonymousAuthor}, {}}}
	people, err := f.Sharing.Authors(ctx, x, v)
	must(t, err)
	if len(people) != 1 || people[library.AnonymousAuthor] != (sharing.Person{Name: "Somebody"}) {
		t.Errorf("moved authors: %+v", people)
	}
}
