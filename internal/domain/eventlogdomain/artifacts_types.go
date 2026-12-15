package eventlogdomain

// Events about the owner's artifacts. The event's thread is the artifact.
const (
	// EventArtifactPublished is a new version (ref: its post), or an
	// unpublished artifact published again (ref: the artifact).
	EventArtifactPublished   = "artifact.published"
	EventArtifactUnpublished = "artifact.unpublished"
	EventArtifactRenamed     = "artifact.renamed"
	EventArtifactDeleted     = "artifact.deleted"
	// EventDraftChanged is a draft saved, discarded or published (ref: the
	// draft). Its thread is the canvas, or empty for a canvas not published yet.
	EventDraftChanged = "draft.changed"
)
