package prepare

import (
	"bytes"
	"path/filepath"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// CheckSecrets refuses a file whose name says it holds secrets (.env,
// .env.*, *.pem, *.key, id_rsa, credentials.json, .npmrc, .netrc and the
// like) or whose first bytes are a private key.
func CheckSecrets(path string, head []byte) error {
	refused := media.SecretFileName(path)
	if !refused && bytes.Contains(head, []byte("-----BEGIN")) && bytes.Contains(head, []byte("PRIVATE KEY-----")) {
		refused = true
	}
	if refused {
		return kernel.Invalid("%s looks like a secrets file; cadenza does not upload it", filepath.Base(path)).
			WithFix("do not show secrets; show a redacted copy or describe the setting instead")
	}
	return nil
}
