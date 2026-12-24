package sharing

// AgentShareInput is `cadenza share`: To a host, or ToPerson.
type AgentShareInput struct {
	To       string `json:"to,omitempty"`
	ToPerson string `json:"to_person,omitempty"`
	Host     string `json:"host,omitempty"`
	Sync     bool   `json:"sync,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// AgentShareOutput says whether it went out or waits for the owner.
type AgentShareOutput struct {
	Status    string `json:"status"`
	Link      string `json:"link,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// PublishRequestView is an agent's publish or send request as the app shows it.
type PublishRequestView struct {
	ID         string `json:"id"`
	ArtifactID string `json:"artifact_id"`
	Title      string `json:"title,omitempty"`
	SessionID  string `json:"session_id"`
	MachineID  string `json:"machine_id"`
	Agent      string `json:"agent"`
	Dest       string `json:"dest"`
	HostID     string `json:"host_id,omitempty"`
	Host       string `json:"host,omitempty"`
	To         string `json:"to,omitempty"`
	Sync       bool   `json:"sync,omitempty"`
	Version    int    `json:"version,omitempty"`
	Number     int    `json:"number,omitempty"`
	Reason     string `json:"reason,omitempty"`
	Status     string `json:"status"`
	CreatedAt  int64  `json:"created_at"`
}

// PublishRequestList is the requests waiting for the owner.
type PublishRequestList struct {
	Requests []PublishRequestView `json:"requests"`
}
