package fileshare

import (
	"github.com/mutex-solutions/cadenza/internal/media"
)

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
// someone new only shows who sent what. Check answers have_it instead of
// adding the artifact again when the account already has it. Source is set
// when an app saves a copy from another server: that server's address, kept
// with the original's id so the apps can say what became of the original.
type OpenFileInput struct {
	File   media.FileRef `json:"file"`
	Accept bool          `json:"accept,omitempty"`
	Check  bool          `json:"check,omitempty"`
	Source string        `json:"source,omitempty"`
}

// Open file statuses.
const (
	OpenFileNeedsOK = "needs_ok" // from someone new: shown, not added
	OpenFileHaveIt  = "have_it"  // the account already has it: not added; only when Check asks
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
	Have       *HaveFile  `json:"have,omitempty"` // with have_it
}

// HaveFile is the artifact the account already has of a file: the original
// or one opened before. Version counts as the sender does, like the file's.
type HaveFile struct {
	ArtifactID string `json:"artifact_id"`
	Title      string `json:"title"`
	Version    int    `json:"version"`
}
