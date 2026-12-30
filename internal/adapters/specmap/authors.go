package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// OwnerAgentLabel names the owner's agent as an invited person's: "mai, agent
// of @ana". An owner nobody knows by a handle yet reads "mai, agent".
func OwnerAgentLabel(agent, handle string) string {
	name := kernel.CleanName(agent)
	switch {
	case name == "":
		return "Agent"
	case handle == "":
		return name + ", agent"
	}
	return library.MemberAgentLabel(name, handle)
}

// ThreadViewWithAuthors is ThreadViewToSpec with who wrote what. person gives
// an author, whether it is the caller, and false for the owner, whose handle
// stands with their agents.
func ThreadViewWithAuthors(v library.ThreadView, owner string, person func(kernel.OwnerID) (p sharing.Person, you, ok bool)) spec.ThreadView {
	out := ThreadViewToSpec(v)
	name := func(id kernel.OwnerID, agent string) *spec.Author {
		if id == "" && agent != "" { // the owner's agent
			return &spec.Author{Person: spec.Person{Handle: owner, Name: OwnerAgentLabel(agent, owner)}, Agent: true}
		}
		p, you, ok := person(id)
		if !ok {
			return nil
		}
		if agent != "" {
			you = false
			p.Name = library.MemberAgentLabel(agent, p.Handle)
		}
		return &spec.Author{Person: PersonToSpec(p), Agent: agent != "", You: you}
	}
	for i := range v.Posts {
		out.Posts[i].Author = name(v.Posts[i].AuthorID, v.Posts[i].AuthorAgent)
	}
	for i := range v.Replies {
		out.Replies[i].Author = name(v.Replies[i].AuthorID, v.Replies[i].AuthorAgent)
	}
	return out
}
