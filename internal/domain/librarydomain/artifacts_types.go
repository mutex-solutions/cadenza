package librarydomain

// Kinds of artifact (ArtifactKind).
const (
	KindPost   = "post"   // an agent's work, from cadenza post
	KindUpload = "upload" // one or more files the owner added in one go
	KindCanvas = "canvas" // a Markdown page the owner wrote, with files attached
)
