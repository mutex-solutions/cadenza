package links

// LinkResolution is what a link points at, as far as the caller may know.
type LinkResolution struct {
	State string `json:"state"`
	Kind  string `json:"kind"`
	// Host is the server the link belongs to, e.g. cadenza.example.com.
	Host string `json:"host"`
	// ID is the artifact id (kind artifact) or the copy's slug.
	ID string `json:"id"`
	// URL is the link's canonical address on its server.
	URL string `json:"url"`
	// Title is set only when the caller may open it.
	Title string `json:"title,omitempty"`
	// ShareID is set on a pending link: the Shared with you item to accept
	// or decline (shared-decide).
	ShareID string `json:"share_id,omitempty"`
}
