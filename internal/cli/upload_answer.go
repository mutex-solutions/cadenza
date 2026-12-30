package cli

import (
	"bytes"
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const storageAnswerLimit = 2048

// stored reports whether the storage itself said that it has the file. S3 and
// a server's own storage say so without a word; a page, or any other text, is
// from something in between.
func stored(status int, answer []byte, readErr error) bool {
	switch status {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		return readErr == nil && len(answer) <= storageAnswerLimit && len(bytes.TrimSpace(answer)) == 0
	}
	return false
}

func errNotStorages() error {
	return kernel.Unavailable("something other than file storage answered the upload").
		WithFix("check the network and any proxy in front of the server; retry the command (it is safe to retry)")
}
