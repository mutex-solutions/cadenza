package kernel

// Defaults for the limits shared across account, sharing and library.
const (
	InvitationsPerDay  = 20
	CopiesPerHour      = 60
	RepeatSendsPerHour = 60
	VersionsPerMinute  = 30
	CommentsPerMinute  = 30
	OpenStreams        = 200
	SharedBytesPerDay  = 100 << 20
)

// AccountLimits is the effective policy for one account. Zero means no limit.
// Streams include waits. Invitations to join and emailed shares count separately.
type AccountLimits struct {
	MaxArtifacts       int64
	MaxBytes           int64
	InvitesPerDay      int
	ShareInvitesPerDay int
	CopiesPerHour      int
	RepeatPerHour      int
	CommentsPerMinute  int
	VersionsPerMinute  int
	SharedBytesPerDay  int64
	Streams            int
}

// DefaultLimits keeps safety limits even on a trusted internal server.
func DefaultLimits(fairUseOff bool) AccountLimits {
	l := AccountLimits{Streams: OpenStreams, SharedBytesPerDay: SharedBytesPerDay}
	if !fairUseOff {
		l.InvitesPerDay, l.ShareInvitesPerDay = InvitationsPerDay, InvitationsPerDay
		l.CopiesPerHour, l.RepeatPerHour = CopiesPerHour, RepeatSendsPerHour
		l.VersionsPerMinute = VersionsPerMinute
		l.CommentsPerMinute = CommentsPerMinute
	}
	return l
}
