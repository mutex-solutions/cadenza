package spec

// Link kinds: what a canonical address points at (R47, ADR-0013).
const (
	LinkArtifact = "artifact" // /a/<id>: an artifact on its own server, for its owner
	LinkPublic   = "public"   // /p/<slug>: a public, read-only copy on a share host
	LinkShared   = "shared"   // /s/<slug>: a copy sent to people, who must sign in
)

// What links/resolve found. The app opens on LinkOpen and LinkPublic, offers
// sign-in on LinkSignIn and explains the rest (R46).
const (
	LinkOpen      = "open"       // the caller may open it
	LinkReadOnly  = "read_only"  // a public copy: open read-only, with Save to library
	LinkSignIn    = "sign_in"    // sign in to this server to open it; says nothing of whether it exists
	LinkNotFound  = "not_found"  // missing, or not shared with the caller
	LinkPending   = "pending"    // a copy sent to the caller, waiting for them to accept: ShareID answers it
	LinkOtherHost = "other_host" // a link to another server: ask that one
)

// LinkQuery is the query of links/resolve.
type LinkQuery struct {
	// URL is the pasted link: https://<host>/a/<id>, /p/<slug>, /s/<slug>,
	// the old /t/<id>, with or without the scheme, or a cadenza://open link.
	URL string `json:"url"`
}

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
