package sharingdomain

import (
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// PrefixHostKey starts every host key, so a leaked one is recognisable.
const PrefixHostKey = "cz_hk_"

// TouchEvery is how often a host key's last use is written.
const TouchEvery = time.Minute

// HostKey lets another server publish copies to its owner's account here
// and change only the copies it made.
type HostKey struct {
	ID         string
	Owner      kernel.OwnerID
	Label      string
	KeyHash    string
	CreatedAt  time.Time
	LastUsedAt time.Time
}

// NewHostKey makes a key and returns it with the secret, shown once.
func NewHostKey(owner kernel.OwnerID, label string, now time.Time) (*HostKey, string, error) {
	label, err := HostKeyLabel(label)
	if err != nil {
		return nil, "", err
	}
	secret := kernel.NewSecret(PrefixHostKey)
	return &HostKey{ID: kernel.NewID("hk"), Owner: owner, Label: label, KeyHash: kernel.HashSecret(secret), CreatedAt: now}, secret, nil
}

// MaxHostKeyLabel is how many characters the name of a key's server may have.
const MaxHostKeyLabel = 80

// HostKeyLabel checks the name a key's server is listed under; an empty one
// is "Another server".
func HostKeyLabel(label string) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		label = "Another server"
	}
	return label, kernel.CheckChars("label", label, MaxHostKeyLabel)
}

// TouchDue reports whether the key's last use is old enough to write again.
func (k *HostKey) TouchDue(now time.Time) bool { return now.Sub(k.LastUsedAt) >= TouchEvery }
