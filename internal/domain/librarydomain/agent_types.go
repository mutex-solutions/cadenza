package librarydomain

// Question statuses.
const (
	QuestionOpen      = "open"
	QuestionAnswered  = "answered"
	QuestionReplaced  = "replaced"
	QuestionDismissed = "dismissed"
)

// Reply kinds.
const (
	ReplyAnswer  = "answer"
	ReplyNote    = "note"
	ReplyVerdict = "verdict"
	ReplyComment = "comment"
	ReplySketch  = "sketch"
)

// Verdicts.
const (
	VerdictApprove        = "approve"
	VerdictRequestChanges = "request_changes"
)

// Thread statuses.
const (
	ThreadActive           = "active"
	ThreadChangesRequested = "changes_requested"
	ThreadReady            = "ready"
	ThreadApproved         = "approved"
	ThreadArchived         = "archived"
)
