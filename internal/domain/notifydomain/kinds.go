package notifydomain

// What a notification is about. The kind is all a push relay ever carries
// besides an id and a count: the app shows a fixed sentence for
// the kind and fetches the details from the server itself.
const (
	KindQuestion = "question" // an agent asks a question
	KindReview   = "review"   // an agent wants your OK, posted work or finished
	KindRequest  = "request"  // an agent wants to read, edit or publish something of yours
	KindPublish  = "publish"  // an agent published something
	KindShared   = "shared"   // an accepted contact shared something with you
	KindTakedown = "takedown" // an admin took a public link of yours down after a report
	KindDevice   = "device"   // a new sign-in to your account
	KindSummary  = "summary"  // what arrived during quiet hours, when they end
	KindTest     = "test"     // Settings → Send a test notification
	KindKey      = "key"      // an agent's program asks to use a key; nothing sends it yet
)

// Kinds are every kind a notification can have.
var Kinds = []string{KindQuestion, KindReview, KindRequest, KindPublish, KindShared, KindTakedown, KindDevice, KindSummary, KindTest, KindKey}
