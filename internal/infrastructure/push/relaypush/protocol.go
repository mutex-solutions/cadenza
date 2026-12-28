package relaypush

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
)

// The push relay's protocol (the relay is client/services/relay).
//
//   - A server is known by its Ed25519 key: its id is ServerID(public key).
//     Nothing is registered at the relay.
//   - The official app registers its native push token at the relay for one
//     server id (POST /v1/handles) and gets an opaque handle back, sealed with
//     the relay's own key. It gives the server only the handle, so the server
//     never sees the token and the handle works for no other server.
//   - The server sends POST /v1/push with a Push body, signed: the
//     HeaderKey and HeaderSignature headers carry its public key and the
//     Ed25519 signature of the exact body bytes. The relay checks the
//     signature, that the handle was made for this server, the time stamp,
//     and its rate limits, then forwards kind, id and badge to Apple or Google.
//     Unless the owner chose "No names", a push also carries
//     the notification's title and body; without them the relay shows fixed
//     wording for the kind.
//   - 410 Gone means the handle's token is no longer registered or the handle
//     expired; the server disables the device so the app registers again.
const (
	PathPush        = "/v1/push"
	PathHandles     = "/v1/handles"
	HeaderKey       = "Cadenza-Key"
	HeaderSignature = "Cadenza-Signature"
	// MaxSkew is how far a push's time stamp may be from the relay's clock.
	MaxSkewSeconds = 300
	// HandleTTLSeconds is how long a relay handle works: 90 days.
	HandleTTLSeconds = 90 * 24 * 60 * 60
	// ProtocolVersion is Push.V.
	ProtocolVersion = 1
	// MaxTokenLength is the longest native push token the relay accepts at
	// registration (POST /v1/handles), in bytes.
	MaxTokenLength = 512
	// MaxHandleLength is the longest sealed handle the relay issues and
	// accepts in a push.
	MaxHandleLength = 1024
	// MaxTextBytes bounds a push's title and its body, each in UTF-8 bytes.
	MaxTextBytes = 512
	// MaxBodyBytes bounds a push request body: enough for a handle of
	// MaxHandleLength and a title and body of MaxTextBytes.
	MaxBodyBytes = 4096
)

// Push is the whole body of a push. Title and Body are what the owner lets
// notifications show, by default who and where: an agent Cadenza knows or a
// person's @name, and the name of the owner's computer. Nothing an agent
// wrote is in them unless the owner chose everything, except that a program
// suggests its computer's name when the owner connects it.
// The relay refuses any other field.
type Push struct {
	V      int    `json:"v"`
	Handle string `json:"handle"`
	Kind   string `json:"kind"`  // spec.Notify*
	ID     string `json:"id"`    // the artifact to open, or empty
	Badge  int    `json:"badge"` // how many things need the owner
	TS     int64  `json:"ts"`    // Unix seconds
	Title  string `json:"title,omitempty"`
	Body   string `json:"body,omitempty"`
}

// Token is what the app registers with the server for the "relay" provider.
type Token struct {
	Handle string `json:"handle"`
}

// ServerID is a server's id at the relay: the base64url SHA-256 of its
// Ed25519 public key.
func ServerID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
