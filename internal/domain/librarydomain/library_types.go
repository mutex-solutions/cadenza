package librarydomain

// Values of LibraryQuery.Who and .Also.
const (
	WhoAll       = "all"
	WhoYours     = "yours"
	WhoAgents    = "agents"
	WhoShared    = "shared"
	AlsoPublic   = "public"   // has a copy on a share host
	AlsoReadable = "readable" // agents can read it beyond the level: a grant or a wider rule
	AlsoApproved = "approved" // you approved it
)

// Group keys.
const (
	GroupYours  = "yours"
	GroupAgents = "agents"
	GroupShared = "shared"
	// GroupMachinePrefix starts a machine's group key, before its id.
	GroupMachinePrefix = "m:"
)
