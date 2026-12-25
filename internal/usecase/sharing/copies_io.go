package sharing

import "github.com/mutex-solutions/cadenza/internal/usecase/library"

// SentCopy is a copy the owner sent, as the apps show it.
type SentCopy struct {
	ID         string `json:"id"`
	ArtifactID string `json:"artifact_id"`
	Title      string `json:"title"`
	Audience   string `json:"audience"`
	HostID     string `json:"host_id,omitempty"`
	Host       string `json:"host,omitempty"`
	Link       string `json:"link,omitempty"`
	To         string `json:"to,omitempty"`
	Version    int    `json:"version"`
	Behind     int    `json:"behind"`
	Sync       string `json:"sync"`
	State      string `json:"state"`
	SentBy     string `json:"sent_by,omitempty"`
	CreatedAt  int64  `json:"created_at"`
	UpdatedAt  int64  `json:"updated_at"`
}

// SentCopyList is the copies of one artifact.
type SentCopyList struct {
	Copies []SentCopy `json:"copies"`
}

// PublishInput publishes a copy to a share host. Version is the published
// version (post seq) to freeze; 0 means the latest.
type PublishInput struct {
	HostID  string `json:"host_id"`
	Sync    bool   `json:"sync,omitempty"`
	Version int    `json:"version,omitempty"`
}

// SendInput sends a copy to a person, here or through a share host. Version
// is the published version (post seq) to freeze; 0 means the latest.
type SendInput struct {
	To      string `json:"to"`
	HostID  string `json:"host_id,omitempty"`
	Sync    bool   `json:"sync,omitempty"`
	Version int    `json:"version,omitempty"`
}

// CopyContent is the frozen version a copy holds. Its JSON is what servers
// send each other, so the tags are the contract's.
type CopyContent struct {
	Title   string           `json:"title"`
	Kind    string           `json:"kind"`
	Author  string           `json:"author"`
	Version int              `json:"version"`
	Summary string           `json:"summary,omitempty"`
	Post    library.PostView `json:"post"`
}

// CopyOrigin is where a copy came from.
type CopyOrigin struct {
	Source     string `json:"source"`
	ArtifactID string `json:"artifact_id"`
	Version    int    `json:"version"`
	Author     string `json:"author"`
	At         int64  `json:"at"`
}

// IncomingCopy is a copy another server sends with a host key.
type IncomingCopy struct {
	// ID is the sender's own id for the copy; a repeated one is answered
	// with the copy already held. Empty from a server that sends none.
	ID       string      `json:"id,omitempty"`
	Audience string      `json:"audience"`
	To       string      `json:"to,omitempty"`
	SentBy   string      `json:"sent_by,omitempty"`
	Content  CopyContent `json:"content"`
	Origin   CopyOrigin  `json:"origin"`
}

// IncomingCopyOutput is the host's answer: the copy's id, link and state.
type IncomingCopyOutput struct {
	ID    string `json:"id"`
	Link  string `json:"link"`
	State string `json:"state"`
}
