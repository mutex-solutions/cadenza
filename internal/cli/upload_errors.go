// Why an upload was not stored.

package cli

import (
	"net/http"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// cutOff reports whether storage refused an upload because it stopped
// arriving: in a server's words, now and before 0.3.23, or in S3's.
func cutOff(status int, answer string) bool {
	return status == http.StatusRequestTimeout || status == http.StatusBadRequest &&
		(strings.Contains(answer, "too slow or was lost") || strings.Contains(answer, "reading upload failed") || strings.Contains(answer, "<Code>RequestTimeout</Code>"))
}

func errCutOff(err error) error {
	return &kernel.Error{Kind: kernel.KindUnavailable, Msg: "the connection was too slow or was lost", Fix: "retry the command (it is safe to retry)", Err: err}
}

// unstored is the error of an upload that got no answer after sent bytes.
func unstored(err error, sent int64) error {
	if sent > 0 {
		return errCutOff(err)
	}
	return &kernel.Error{Kind: kernel.KindUnavailable, Msg: "file storage is unreachable", Fix: "check the network; retry the command (it is safe to retry)", Err: err}
}

// errNoRoom is the error of an upload the server had no room for.
func errNoRoom() error {
	return kernel.Unavailable("the server's disk is full").
		WithFix("ask whoever runs the server to make room on it, then retry the command (it is safe to retry)")
}
