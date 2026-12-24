package spec

// RetentionChoices are the ways to keep archived artifacts, in days; 0
// keeps them for good (Settings, Data).
var RetentionChoices = []int{0, 30, 90}

// DeleteGraceDays is how long a deleted artifact's posts, replies and files
// stay before they are removed for good.
const DeleteGraceDays = 7

// DeleteArtifactOutput answers a delete.
type DeleteArtifactOutput struct {
	// RestoreDays is how many days artifact-restore can undo it; a server
	// from before that call leaves it out.
	RestoreDays int `json:"restore_days,omitempty"`
	// CopiesRemoved is how many copies artifact-delete-copies removed first.
	CopiesRemoved int `json:"copies_removed,omitempty"`
}

// Retention is how long archived artifacts are kept.
type Retention struct {
	// ArchivedDays: an artifact archived this many days ago is deleted; 0
	// keeps archived artifacts.
	ArchivedDays int `json:"archived_days"`
	// GraceDays is how long a deleted artifact's content stays before it is
	// removed for good.
	GraceDays int `json:"grace_days"`
}

// RetentionInput sets how long archived artifacts are kept.
type RetentionInput struct {
	ArchivedDays int `json:"archived_days"`
}
