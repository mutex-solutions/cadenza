package main

import "strings"

// AgentGuideReference renders docs/reference/agent-guide.md: the agent guide
// as the docs site shows it, under its own title.
func AgentGuideReference() string {
	body := Guide()
	// Drop the guide's own note and "# Cadenza" heading; the page has both.
	for range 2 {
		_, body, _ = strings.Cut(body, "\n")
	}
	intro := "What `cadenza setup` teaches your agents, word for word. Agents load it as a skill, and " +
		"`cadenza setup --print` prints it, also without a connection. It is kept short because they load it into every session.\n"
	return page("Agent guide", "The guide Cadenza installs for your agents: when to post and ask, the commands and the exit codes.", intro+body)
}
