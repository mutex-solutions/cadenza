package mcptools

import "github.com/mutex-solutions/cadenza/internal/spec"

// ShownTrace is a trace as an agent reads it. The server names people to
// agents by handle only; the empty rest of a person cost more than the event.
type ShownTrace struct {
	Lines []shownLine `json:"lines"`
	Next  int64       `json:"next,omitempty"`
}

type shownLine struct {
	spec.TraceLine
	Person *shownPerson `json:"person,omitempty"`
	About  *shownPerson `json:"about,omitempty"`
}

type shownPerson struct {
	spec.Person
	ID     string `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	Server string `json:"server,omitempty"`
}

// ShownTraceOf is t without the empty fields of its people.
func ShownTraceOf(t spec.Trace) ShownTrace {
	out := ShownTrace{Lines: make([]shownLine, len(t.Lines)), Next: t.Next}
	for i, l := range t.Lines {
		out.Lines[i] = shownLine{TraceLine: l, Person: shownPersonOf(l.Person), About: shownPersonOf(l.About)}
	}
	return out
}

func shownPersonOf(p *spec.Person) *shownPerson {
	if p == nil {
		return nil
	}
	return &shownPerson{Person: *p, ID: p.ID, Name: p.Name, Server: p.Server}
}
