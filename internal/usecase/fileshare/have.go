// Which artifacts an account already has of a file: the original, when the account exported it, and what it opened
// from files before.

package fileshare

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// maxOpened is how many artifacts opened from one original are remembered.
const maxOpened = 10

// openedKey names the artifacts owner opened from one original. The sender's
// key is part of it: an id alone is only the sender's word, so another sender
// could name the same one. Hashed, because the id's length is the sender's too.
func openedKey(owner kernel.OwnerID, m cadenzafile.Manifest) string {
	sum := sha256.Sum256([]byte(m.Sender.Key + "\n" + m.Artifact.ID))
	return "file_opened:" + string(owner) + ":" + hex.EncodeToString(sum[:])
}

// have finds what owner already has of the file's artifact: the original
// first, then what was opened from the same version, then what was opened
// last. It is nil when nothing is left of any of them.
func (s *Service) have(ctx context.Context, owner kernel.OwnerID, m cadenzafile.Manifest) (*HaveFile, error) {
	if m.Artifact.ID == "" {
		return nil, nil
	}
	if m.Sender.Key == s.ownKey(owner) {
		if h, err := s.stillThere(ctx, owner, m.Artifact.ID); h != nil || err != nil {
			return h, err
		}
	}
	ids, err := opened(ctx, s.d.Settings, owner, m)
	if err != nil {
		return nil, err
	}
	var last *HaveFile
	for i := len(ids) - 1; i >= 0; i-- {
		h, err := s.stillThere(ctx, owner, ids[i])
		if err != nil {
			return nil, err
		}
		if h == nil {
			continue
		}
		// The number on the sender's side; the opened artifact counts its own from 1.
		if o, err := s.Origin(ctx, owner, ids[i]); err != nil {
			return nil, err
		} else if o != nil {
			h.Version = o.Version
		}
		if h.Version == m.Artifact.Version {
			return h, nil
		}
		if last == nil {
			last = h
		}
	}
	return last, nil
}

// stillThere is the owner's artifact at its latest version, or nil when it is gone.
func (s *Service) stillThere(ctx context.Context, owner kernel.OwnerID, id string) (*HaveFile, error) {
	ex, err := s.d.Library.Export(ctx, owner, id, 0)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &HaveFile{ArtifactID: ex.ID, Title: ex.Title, Version: ex.Version}, nil
}

func opened(ctx context.Context, st Settings, owner kernel.OwnerID, m cadenzafile.Manifest) ([]string, error) {
	v, err := st.GetSetting(ctx, openedKey(owner, m))
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	if err := json.Unmarshal([]byte(v), &ids); err != nil {
		return nil, kernel.Internal(err, "the list of artifacts opened from a file is unreadable")
	}
	return ids, nil
}

// withOpened is the setting that lists what was opened from one original, ids
// so far, with id added.
func withOpened(ids []string, id string) (string, error) {
	ids = append(slices.Clone(ids), id)
	ids = ids[max(0, len(ids)-maxOpened):]
	v, err := json.Marshal(ids)
	if err != nil {
		return "", kernel.Internal(err, "encode the artifacts opened from a file")
	}
	return string(v), nil
}
