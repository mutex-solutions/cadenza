package sharing

// AgentPublishing says whether agents may make public links without asking.
type AgentPublishing struct {
	On     bool
	Notice bool
	Hosts  []AgentPublishingHost
}

// AgentPublishingHost is a source that takes public links, with its switch.
type AgentPublishingHost struct {
	ID               string
	Name             string
	URL              string
	AgentsMayPublish bool
}

// PublishedLink is who made a public link, and whether it keeps up to date.
type PublishedLink struct {
	Agent     string
	MachineID string
	Sync      bool
}
