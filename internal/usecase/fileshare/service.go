package fileshare

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"os"
	"strings"
	"unicode"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// MaxSenderName bounds the name a file shows as its sender.
const MaxSenderName = 80

// defaultSender is the sender name before the owner gives one.
const defaultSender = "Cadenza user"

// Deps are the service's ports and its signing key.
type Deps struct {
	Library  Library
	Files    Files
	Blobs    Blobs
	Settings Settings
	Clock    kernel.Clock
	// Key is the server's key; each account signs with one derived from it.
	Key ed25519.PrivateKey
	// Quota refuses opening or exporting a file over the account's storage
	// limit; nil for none.
	Quota Quota
	// TempDir holds files while they are packed or opened ("" for the system's).
	TempDir string
	Limits  cadenzafile.Limits
}

// Service exports and opens .cadenza files.
type Service struct{ d Deps }

// NewService returns the service; zero Limits mean cadenzafile.DefaultLimits.
func NewService(d Deps) *Service {
	if d.Limits == (cadenzafile.Limits{}) {
		d.Limits = cadenzafile.DefaultLimits
	}
	return &Service{d: d}
}

func (s *Service) tempFile(pattern string) (*os.File, error) {
	f, err := os.CreateTemp(s.d.TempDir, pattern)
	if err != nil {
		e := kernel.Unavailable("no room for a temporary file")
		e.Err = err
		return nil, e
	}
	return f, nil
}

// senderName is the name to sign with: the one given (and kept), or the
// one kept from last time.
func (s *Service) senderName(ctx context.Context, owner kernel.OwnerID, given string) (string, error) {
	key := "file_sender_name:" + string(owner)
	if given = strings.TrimSpace(given); given != "" {
		if err := checkName(given); err != nil {
			return "", err
		}
		return given, s.d.Settings.SetSetting(ctx, key, given)
	}
	v, err := s.d.Settings.GetSetting(ctx, key)
	if kernel.Is(err, kernel.KindNotFound) {
		return defaultSender, nil
	}
	return v, err
}

// checkName refuses sender names that are too long or hold control
// characters, so a name cannot pose as other text.
func checkName(name string) error {
	if name == "" || len([]rune(name)) > MaxSenderName || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return kernel.Invalid("a sender name is 1 to %d characters, without control characters", MaxSenderName)
	}
	return nil
}

func acceptedKey(owner kernel.OwnerID, key string) string {
	return "file_sender_ok:" + string(owner) + ":" + key
}

func originKey(owner kernel.OwnerID, id string) string {
	return "file_origin:" + string(owner) + ":" + id
}

// Origin is where an artifact opened from a file came from; nil for any
// other artifact.
func (s *Service) Origin(ctx context.Context, owner kernel.OwnerID, id string) (*library.FileOrigin, error) {
	v, err := s.d.Settings.GetSetting(ctx, originKey(owner, id))
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var o library.FileOrigin
	if err := json.Unmarshal([]byte(v), &o); err != nil {
		return nil, kernel.Internal(err, "the origin of %s is unreadable", id)
	}
	return &o, nil
}
