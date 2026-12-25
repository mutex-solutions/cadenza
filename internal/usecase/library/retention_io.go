package library

// DeleteGraceDays is how long a deleted artifact's posts, replies and files
// stay before they are removed for good.
const DeleteGraceDays = 7

// RetentionSetting is how long archived artifacts are kept.
type RetentionSetting struct {
	// ArchivedDays: an artifact archived this many days ago is deleted; 0
	// keeps archived artifacts.
	ArchivedDays int `json:"archived_days"`
	// GraceDays is how long a deleted artifact's content stays before it is
	// removed for good.
	GraceDays int `json:"grace_days"`
	// AgentsArchiveOthers lets agents archive other agents' work.
	AgentsArchiveOthers bool `json:"agents_archive_others"`
}
