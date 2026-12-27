package spec

// Share hosts: the servers your copies go out through

// ShareHost is a server you publish copies to, as Settings → Sources shows it.
type ShareHost struct {
	Here bool   `json:"here,omitempty"`
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
	// AgentsMayPublish lets agents make public links there to anything they
	// can open, without asking.
	AgentsMayPublish bool `json:"agents_may_publish"`
	// Publishes is "<your server> publishes copies here": it signs in to
	// the host itself, so Update copy works while the app is closed.
	Publishes bool `json:"publishes"`
	// Disconnected is true once the host refused this server's key: it was
	// disconnected there, so nothing can be published, updated or removed
	// through it until it is connected again.
	Disconnected bool       `json:"disconnected,omitempty"`
	Copies       []SentCopy `json:"copies"`
	CreatedAt    int64      `json:"created_at"`
}

// ShareHostList is every share host.
type ShareHostList struct {
	Hosts []ShareHost `json:"hosts"`
}

// ShareHostInput adds a share host with a key made on it (Settings → host keys there).
type ShareHostInput struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Key  string `json:"key"`
}

// ShareHostCan is what a share host is able to do, asked from it now. An older
// one does none of it: Unpublish works there.
type ShareHostCan struct {
	Templates bool `json:"templates,omitempty"`
	Drawings  bool `json:"drawings,omitempty"`
	// SetPages: end a public page, switch it off and on, reset its link.
	SetPages bool `json:"set_pages"`
	// Tell: tell people there about a public page.
	Tell bool `json:"tell"`
	// MatchEmail: an invite is for the invited address only.
	MatchEmail bool `json:"match_email"`
	// NoMail: it sends no email at all, so whoever is told has to look there.
	NoMail bool `json:"no_mail,omitempty"`
	// CopyLinks: hold a copy by link (copy-link-create).
	CopyLinks bool `json:"copy_links"`
}

// ShareHostSettings changes a host's name or switches; unset fields stay.
type ShareHostSettings struct {
	Name             *string `json:"name,omitempty"`
	AgentsMayPublish *bool   `json:"agents_may_publish,omitempty"`
	Publishes        *bool   `json:"publishes,omitempty"`
	Key              *string `json:"key,omitempty"`
}

// AgentHost is a share host as an agent sees it (`cadenza hosts`).
type AgentHost struct {
	Name             string `json:"name"`
	URL              string `json:"url"`
	AgentsMayPublish bool   `json:"agents_may_publish"`
}

// AgentHostList is every share host, for agents.
type AgentHostList struct {
	Hosts []AgentHost `json:"hosts"`
}
