package library

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
)

// traced reports whether the trace takes a line with the word.
func traced(action string) bool {
	return (&TraceLine{Owner: "o_1", ArtifactID: "t_1", By: ByPerson("o_1"), Action: action}).Check() == nil
}

// Every way to answer has a word of its own in the trace, and every word the
// code writes is one the trace takes.
func TestWhatTheTraceCallsAReply(t *testing.T) {
	for want, rep := range map[string]Reply{
		librarydomain.TraceSkipped:   {Kind: librarydomain.ReplyAnswer, Skipped: true},
		librarydomain.TraceApproved:  {Kind: librarydomain.ReplyAnswer, Verdict: librarydomain.VerdictApprove},
		librarydomain.TraceChanges:   {Kind: librarydomain.ReplyAnswer, Verdict: librarydomain.VerdictRequestChanges},
		librarydomain.TraceAnswered:  {Kind: librarydomain.ReplyAnswer},
		librarydomain.TraceCommented: {Kind: librarydomain.ReplyNote},
	} {
		if got := replyAction(&rep); got != want || !traced(got) {
			t.Errorf("%+v is %q, want %q", rep, got, want)
		}
	}
	for status, want := range map[string]string{librarydomain.ThreadApproved: librarydomain.TraceApproved,
		librarydomain.ThreadArchived: librarydomain.TraceArchived, librarydomain.ThreadActive: librarydomain.TraceReopened} {
		if got := statusAction(status); got != want {
			t.Errorf("%s is %q, want %q", status, got, want)
		}
	}
	for kind, action := range changeAction {
		if !traced(action) {
			t.Errorf("%s writes %q, which the trace refuses", kind, action)
		}
	}
}
