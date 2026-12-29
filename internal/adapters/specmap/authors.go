package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// ThreadViewWithAuthors is ThreadViewToSpec with who wrote what. person gives
// an author, whether it is the caller, and false for the owner.
func ThreadViewWithAuthors(v library.ThreadView, person func(kernel.OwnerID) (p sharing.Person, you, ok bool)) spec.ThreadView {
	out := ThreadViewToSpec(v)
	name := func(id kernel.OwnerID, agent string) *spec.Author {
		if id == "" && agent != "" { // the owner's agent
			return &spec.Author{Person: spec.Person{Name: agent}}
		}
		p, you, ok := person(id)
		if !ok {
			return nil
		}
		if agent != "" {
			you = false
			p.Name = library.MemberAgentLabel(agent, p.Handle)
		}
		return &spec.Author{Person: PersonToSpec(p), You: you}
	}
	for i := range v.Posts {
		out.Posts[i].Author = name(v.Posts[i].AuthorID, v.Posts[i].AuthorAgent)
	}
	for i := range v.Replies {
		out.Replies[i].Author = name(v.Replies[i].AuthorID, v.Replies[i].AuthorAgent)
	}
	return out
}
