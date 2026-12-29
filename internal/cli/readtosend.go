package cli

import (
	"errors"
	"os"

	"github.com/mutex-solutions/cadenza/internal/cli/prepare"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// readToSend reads a local file whose text goes to the server. A secrets file
// is refused, as it is when it is posted.
func (a *App) readToSend(path string) ([]byte, error) {
	b, err := os.ReadFile(a.abs(path))
	if err != nil {
		return nil, err
	}
	return b, prepare.CheckSecrets(a.abs(path), b[:min(len(b), 512)])
}

// notRead is why readToSend gave no text: its refusal as it is, anything else
// in the words what, with fix.
func notRead(err error, what, fix string) error {
	var refused *kernel.Error
	if errors.As(err, &refused) {
		return refused
	}
	return kernel.Invalid("%s: %v", what, err).WithFix("%s", fix)
}
