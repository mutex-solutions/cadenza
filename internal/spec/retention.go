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
	// AgentsArchiveOthers lets agents archive other agents' work. A server
	// from before agents could archive leaves it out.
	AgentsArchiveOthers bool `json:"agents_archive_others"`
}

// RetentionInput changes what it names and leaves the rest.
type RetentionInput struct {
	ArchivedDays        *int  `json:"archived_days,omitempty"`
	AgentsArchiveOthers *bool `json:"agents_archive_others,omitempty"`
}

// ArchivedBy is the agent (its id) that archived an artifact, and when
// (Unix ms). Reopening the artifact brings it back as it was.
type ArchivedBy struct {
	Agent string `json:"agent"`
	At    int64  `json:"at"`
}

// ArchivedSeenInput names rows an agent archived that the owner has just seen
// in Archived. Retention doesn't delete them before that.
type ArchivedSeenInput struct {
	Rows []ArchivedRow `json:"rows"`
}

// ArchivedRow is a row of Archived: the artifact and its archived_by.at,
// which tells this archiving from a later one.
type ArchivedRow struct {
	ID string `json:"id"`
	At int64  `json:"at"`
}

// UnsentInput says whether this phone or browser holds an answer or a comment
// on the artifact that wasn't sent. Never the words. While one does, agents
// can't archive the artifact.
type UnsentInput struct {
	Unsent bool `json:"unsent"`
}
