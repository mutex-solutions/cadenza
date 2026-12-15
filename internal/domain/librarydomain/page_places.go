package librarydomain

import "strings"

// Places are the owner's machines, agents and repos. Search matches their
// names here, in Go, rather than in SQL: an owner has few, and Go folds
// case the same way for every language on both engines (SQLite's lower()
// folds only ASCII, so "VM-MÜNCHEN" would match differently).
type Places struct {
	Machines []Place
	Agents   []string
	Repos    []string
}

// Place is a machine's id and name.
type Place struct {
	ID, Name string
}

// PlaceMatch is what one search word matches by name: machines by id, and
// the agents and repos whose sessions' artifacts it finds.
type PlaceMatch struct {
	MachineIDs []string
	Agents     []string
	Repos      []string
}

// Match returns, for each word, the machines, agents and repos whose name
// contains it, ignoring case.
func (p Places) Match(words []string) []PlaceMatch {
	out := make([]PlaceMatch, len(words))
	for i, w := range words {
		w = strings.ToLower(w)
		for _, m := range p.Machines {
			if strings.Contains(strings.ToLower(m.Name), w) {
				out[i].MachineIDs = append(out[i].MachineIDs, m.ID)
			}
		}
		out[i].Agents = containing(p.Agents, w)
		out[i].Repos = containing(p.Repos, w)
	}
	return out
}

func containing(names []string, w string) []string {
	var out []string
	for _, n := range names {
		if strings.Contains(strings.ToLower(n), w) {
			out = append(out, n)
		}
	}
	return out
}
