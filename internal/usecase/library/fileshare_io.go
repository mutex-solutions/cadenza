package library

// FileOrigin marks an artifact opened from a file: "From a file · <name>".
type FileOrigin struct {
	Sender      string `json:"sender"`
	Fingerprint string `json:"fingerprint"`
	Title       string `json:"title"`   // as the sender named it
	Version     int    `json:"version"` // on the sender's side
	OpenedAt    int64  `json:"opened_at"`
	// Source and ArtifactID are where the original is, on a copy an app saved
	// from another server; empty for a file opened by hand.
	Source     string `json:"source,omitempty"`
	ArtifactID string `json:"artifact_id,omitempty"`
}
