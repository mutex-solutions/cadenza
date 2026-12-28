package library

import "github.com/mutex-solutions/cadenza/internal/domain/accessdomain"

const anAgent = "An agent"

// Who is how a notification names an agent or a person.
type Who struct {
	Name string // in the words they chose themselves
	// Known has none of those: an agent Cadenza knows or "An agent", or a
	// person's @name, "" when they have none.
	Known string
}

// AgentWho names an agent by its name or its display name.
func AgentWho(agent string) Who {
	known, ok := accessdomain.KnownAgent(agent)
	if !ok {
		known = anAgent
	}
	return Who{Name: accessdomain.AgentLabel(agent), Known: known}
}

// PersonWho names a person by their name, or their handle when they have none.
func PersonWho(name, handle string) Who {
	w := Who{Name: name}
	if handle != "" {
		w.Known = "@" + handle
	}
	return w
}

// memberAgentWho names an invited person's agent.
func memberAgentWho(agent, handle string) Who {
	w := Who{Name: MemberAgentLabel(agent, handle)}
	if known, ok := accessdomain.KnownAgent(agent); ok {
		w.Known = MemberAgentLabel(known, handle)
	} else if w.Known = anAgent + " of an invited person"; handle != "" {
		w.Known = anAgent + " of @" + handle
	}
	return w
}
