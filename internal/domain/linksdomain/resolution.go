package linksdomain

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
