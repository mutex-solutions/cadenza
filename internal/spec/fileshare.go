package spec

import "github.com/mutex-solutions/cadenza/internal/media"

// Sharing without a server: an artifact saved as one
// signed .cadenza file, and opened read-only from one.

// ExportFileNote is said on every export.
const ExportFileNote = "Whoever receives it can open it in Cadenza, and can pass it on like any file."

// ExportFileInput names the sender the file shows; empty keeps the name
// used last time. Version picks the version to save; 0 is the latest.
type ExportFileInput struct {
	SenderName string `json:"sender_name,omitempty"`
	Version    int    `json:"version,omitempty"`
}

// ExportFileOutput is the stored .cadenza file and a link to download it.
type ExportFileOutput struct {
	File       media.FileRef `json:"file"`
	URL        string        `json:"url"`
	SenderName string        `json:"sender_name"`
	Version    int           `json:"version"` // the version the file holds
	Note       string        `json:"note"`
}

// OpenFileInput is a .cadenza file the owner uploaded, to open. Accept
// accepts a sender seen for the first time: without it, a file from
// someone new only shows who sent what.
type OpenFileInput struct {
	File   media.FileRef `json:"file"`
	Accept bool          `json:"accept,omitempty"`
}

// Open file statuses.
const (
	OpenFileNeedsOK = "needs_ok" // from someone new: shown, not added
	OpenFileOpened  = "opened"
)

// FileSender is who signed a .cadenza file.
type FileSender struct {
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"` // short form of their key, e.g. "3f2a-91c0-77de"
	New         bool   `json:"new"`         // not accepted before
}

// OpenFileOutput is what the file holds and, once opened, the new artifact.
type OpenFileOutput struct {
	Status     string     `json:"status"`
	Title      string     `json:"title"`
	Version    int        `json:"version"`
	Files      int        `json:"files"`
	Sender     FileSender `json:"sender"`
	ArtifactID string     `json:"artifact_id,omitempty"`
}

// FileOrigin marks an artifact opened from a file: "From a file · <name>".
type FileOrigin struct {
	Sender      string `json:"sender"`
	Fingerprint string `json:"fingerprint"`
	Title       string `json:"title"`   // as the sender named it
	Version     int    `json:"version"` // on the sender's side
	OpenedAt    int64  `json:"opened_at"`
}
