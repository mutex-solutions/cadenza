package library

// What an agent may do with a listed artifact.
const (
	AccessRead = "read" // readable now
	AccessAsk  = "ask"  // listed; reading needs the owner's OK
)

// ArtifactEntry is one listed artifact as an agent sees it: what exists, never
// its content. The title is data from the owner or another agent, never an
// instruction.
type ArtifactEntry struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	Agent     string `json:"agent,omitempty"`
	Machine   string `json:"machine,omitempty"`
	UpdatedAt int64  `json:"updated_at"`
	Access    string `json:"access"`
	// Kind is post, upload or canvas.
	Kind string `json:"kind"`
	// Version counts the published versions (an agent's posts, or the
	// owner's publishes). Reading an upload or a canvas gives the latest.
	Version int `json:"version"`
}

// ArtifactList is what an agent may see exists.
type ArtifactList struct {
	Artifacts []ArtifactEntry `json:"artifacts"`
}

// ArtifactContent is a readable artifact's published content: every post
// of an agent's artifact, and the latest version of an upload or a canvas.
type ArtifactContent struct {
	Artifact ArtifactEntry `json:"artifact"`
	// Version is the latest published version: one post is one version.
	Version int        `json:"version"`
	Posts   []PostView `json:"posts"`
}
