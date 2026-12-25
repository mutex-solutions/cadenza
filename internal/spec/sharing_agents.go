package spec

// Agents making public links without asking.

// AgentPublishing says whether agents may make public links to what they can
// open without asking you.
type AgentPublishing struct {
	// On is true when at least one of Hosts lets them: whatever lets an
	// agent read something then lets it publish that too.
	On bool `json:"on"`
	// Notice asks the app to say so once, with the switches: agents could
	// publish only their own work before the server was updated.
	Notice bool `json:"notice"`
	// Hosts are the share hosts that take public links now.
	Hosts []AgentPublishingHost `json:"hosts"`
}

// AgentPublishingHost is one share host's switch; share-host-set changes it.
type AgentPublishingHost struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	URL              string `json:"url"`
	AgentsMayPublish bool   `json:"agents_may_publish"`
}
