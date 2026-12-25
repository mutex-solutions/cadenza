// Library search matches names in Go so both databases use the same rules.

package librarydomain

import "strings"

// Places are the owner's machines, agents and repos. Search matches their
// names here, in Go, rather than in SQL: an owner has few, and Go folds
// case and accents the same way on both engines.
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

// Empty is whether the word matches no name.
func (m PlaceMatch) Empty() bool { return len(m.MachineIDs)+len(m.Agents)+len(m.Repos) == 0 }

// Match returns stored keys for each word, even when it matches an agent's display name.
func (p Places) Match(words []string, lower, agentLabel func(string) string) []PlaceMatch {
	machines := make([]string, len(p.Machines))
	agents := each(p.Agents, func(key string) string {
		return lower(key + "\n" + agentLabel(key))
	})
	repos := each(p.Repos, lower)
	for i, m := range p.Machines {
		machines[i] = lower(m.Name)
	}
	out := make([]PlaceMatch, len(words))
	for i, w := range words {
		for j, m := range p.Machines {
			if strings.Contains(machines[j], w) {
				out[i].MachineIDs = append(out[i].MachineIDs, m.ID)
			}
		}
		out[i].Agents = containing(p.Agents, agents, w)
		out[i].Repos = containing(p.Repos, repos, w)
	}
	return out
}

func each(names []string, lower func(string) string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = lower(n)
	}
	return out
}

// containing lists the names whose lowercase text holds w.
func containing(names, lowered []string, w string) []string {
	var out []string
	for i, n := range names {
		if strings.Contains(lowered[i], w) {
			out = append(out, n)
		}
	}
	return out
}
