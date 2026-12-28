package librarydomain

// Question statuses.
const (
	QuestionOpen      = "open"
	QuestionAnswered  = "answered"
	QuestionReplaced  = "replaced"
	QuestionDismissed = "dismissed"
	// QuestionWithdrawn: the agent that asked took the question back.
	QuestionWithdrawn = "withdrawn"
)

// Reply kinds.
const (
	ReplyAnswer  = "answer"
	ReplyNote    = "note"
	ReplyVerdict = "verdict"
	ReplyComment = "comment"
	ReplySketch  = "sketch"
)

// Decisions on a proposal.
const (
	DecisionApprove = "approve"
	DecisionChange  = "change"
	DecisionReject  = "reject"
)

// Where a search found its words inside an artifact (Found.In).
const (
	FoundText     = "text"     // the newest version's text
	FoundQuestion = "question" // a question
	FoundAnswer   = "answer"   // what the owner wrote
	FoundReply    = "reply"    // the agent's reply to it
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

// Kinds of artifact (ArtifactKind).
const (
	KindPost    = "post" // an agent's work, from cadenza post
	KindDrawing = "drawing"
	KindPage    = "page"
	KindUpload  = "upload" // one or more files the owner added in one go
	KindCanvas  = "canvas" // a Markdown page the owner wrote, with files attached
)

// Values of LibraryQuery.Who and .Also.
const (
	WhoAll       = "all"
	WhoYours     = "yours"
	WhoAgents    = "agents"
	WhoShared    = "shared"
	AlsoOnlyYou  = "only_you" // nobody else can open it: no person, no agent, no public page, no copy
	AlsoPublic   = "public"   // has a public page anybody can open
	AlsoReadable = "readable" // agents can read it beyond the level: a grant or a wider rule
	AlsoApproved = "approved" // you approved it
	AlsoArchived = "archived" // you archived it; only archived artifacts
)

// Group keys.
const (
	GroupYours  = "yours"
	GroupAgents = "agents"
	GroupShared = "shared"
	// GroupMachinePrefix starts a machine's group key, before its id.
	GroupMachinePrefix = "m:"
	// GroupClientPrefix starts a phone's or browser's group key, before its
	// name: signing in again keeps the name, so its work stays in one group.
	GroupClientPrefix = "c:"
)
