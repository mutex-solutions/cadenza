package spec

import "github.com/mutex-solutions/cadenza/internal/media"

// UploadRequest lists files the caller wants to store, by content hash.
type UploadRequest struct {
	Files []media.FileRef `json:"files"`
}

// UploadResponse says which files are new and gives a signed upload for each.
// Files already stored are listed in Existing and need no upload.
type UploadResponse struct {
	Uploads  []Upload `json:"uploads"`
	Existing []string `json:"existing"`
	// KeepsIDs is true from a server that keeps the id another server sends
	// with a copy (IncomingCopy.ID); only incoming-upload sets it.
	KeepsIDs bool `json:"keeps_ids,omitempty"`
	// SetsPages is true from a server that ends public copies and switches
	// them off (incoming-copy-set); only incoming-upload sets it.
	SetsPages bool `json:"sets_pages,omitempty"`
	// TellsPeople is true from a server that tells people about a public copy
	// (incoming-copy-tell), and MatchesEmail from one whose invites are for the
	// invited address only; only incoming-upload sets them.
	TellsPeople  bool `json:"tells_people,omitempty"`
	MatchesEmail bool `json:"matches_email,omitempty"`
	// NoMail is true from a server that sends no email; only incoming-upload
	// sets it.
	NoMail    bool `json:"no_mail,omitempty"`
	Templates bool `json:"templates,omitempty"`
	Drawings  bool `json:"drawings,omitempty"`
	// CopyLinks is true from a server that holds copies by link; only
	// incoming-upload sets it.
	CopyLinks bool `json:"copy_links,omitempty"`
}

// Upload is one signed PUT, straight to object storage.
type Upload struct {
	SHA256  string            `json:"sha256"`
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
	Expires int64             `json:"expires"` // unix ms
}

// FileQuery is the query string of GET /api/v1/files/{sha256}.
type FileQuery struct {
	// Name is what the file downloads as: its name in the post or reply being
	// read, since the same bytes may have another name elsewhere.
	Name string `json:"name,omitempty"`
}

// FileURL is a signed download link.
type FileURL struct {
	URL       string `json:"url"`
	Expires   int64  `json:"expires"`
	ExpiresIn int    `json:"expires_in,omitempty"` // seconds, for a device whose clock is wrong
}
