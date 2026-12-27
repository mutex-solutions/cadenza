package sharing

// ShareHost is a share host with the copies sent there.
type ShareHost struct {
	Here             bool       `json:"here,omitempty"`
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	URL              string     `json:"url"`
	AgentsMayPublish bool       `json:"agents_may_publish"`
	Publishes        bool       `json:"publishes"`
	Disconnected     bool       `json:"disconnected,omitempty"`
	Copies           []SentCopy `json:"copies"`
	CreatedAt        int64      `json:"created_at"`
}

// ShareHostCan is what a share host is able to do.
type ShareHostCan struct {
	Templates  bool `json:"templates,omitempty"`
	Drawings   bool `json:"drawings,omitempty"`
	SetPages   bool `json:"set_pages"`
	Tell       bool `json:"tell"`
	MatchEmail bool `json:"match_email"`
	NoMail     bool `json:"no_mail,omitempty"`
	CopyLinks  bool `json:"copy_links"`
}

// can is what this server is able to do for another.
func (s *Service) can() ShareHostCan {
	return ShareHostCan{Templates: true, Drawings: true, SetPages: true, Tell: true, MatchEmail: true, NoMail: s.noMail(), CopyLinks: s.publicMode() && s.d.Sealer != nil}
}

// ShareHostList is every share host.
type ShareHostList struct {
	Hosts []ShareHost `json:"hosts"`
}

// ShareHostInput adds a share host with a key made on it.
type ShareHostInput struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Key  string `json:"key"`
}

// ShareHostSettings changes a host; nil fields stay as they are.
type ShareHostSettings struct {
	Name             *string `json:"name,omitempty"`
	AgentsMayPublish *bool   `json:"agents_may_publish,omitempty"`
	Publishes        *bool   `json:"publishes,omitempty"`
	Key              *string `json:"key,omitempty"`
}

// AgentHost is a share host as agents see it: no copies, no key.
type AgentHost struct {
	Name             string `json:"name"`
	URL              string `json:"url"`
	AgentsMayPublish bool   `json:"agents_may_publish"`
}

// AgentHostList is `cadenza hosts`.
type AgentHostList struct {
	Hosts []AgentHost `json:"hosts"`
}

// HostKeyView is a host key without its secret.
type HostKeyView struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt int64  `json:"last_used_at,omitempty"`
}

// HostKeyList is the keys other servers publish here with.
type HostKeyList struct {
	Keys []HostKeyView `json:"keys"`
}

// HostKeyOutput is a new host key; the secret is shown once.
type HostKeyOutput struct {
	ID  string `json:"id"`
	Key string `json:"key"`
}
