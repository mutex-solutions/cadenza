package account

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Settings sync, like VS Code's: a client that turned sync on keeps its
// appearance, notification choices and sources in one small document per
// category. Each key carries when and by which client it changed; the server
// keeps the newer value per key, so clients never conflict. Credentials are
// never synced. A removed source is a key whose value says so (a tombstone),
// so the removal reaches every client instead of coming back from one that
// still lists it.

// SyncCategories are what may sync.
var SyncCategories = map[string]bool{"appearance": true, "notifications": true, "sources": true, "notes": true}

// SyncedValue is one setting: its value, when it changed (ms) and by which
// client.
type SyncedValue struct {
	V  json.RawMessage `json:"v"`
	T  int64           `json:"t"`
	By string          `json:"by,omitempty"`
}

// SyncedDoc is one category's settings, by key.
type SyncedDoc map[string]SyncedValue

// maxSyncedBytes bounds one category's document.
const maxSyncedBytes = 64 << 10

// maxSkew is how far ahead of the server a client's clock may stamp a
// setting; later stamps are pulled back to now, so one broken clock cannot win
// every merge for good.
const maxSkew = 24 * time.Hour

func syncKey(owner kernel.OwnerID, category string) string {
	return fmt.Sprintf("sync:%s:%s", owner, category)
}

func checkCategory(category string) error {
	if !SyncCategories[category] {
		return kernel.Invalid("%q doesn't sync: use appearance, notifications, sources or notes", category)
	}
	return nil
}

// Synced is the owner's stored settings for one category; empty when none.
func (s *Service) Synced(ctx context.Context, owner kernel.OwnerID, category string) (SyncedDoc, error) {
	if err := checkCategory(category); err != nil {
		return nil, err
	}
	raw, err := s.d.Settings.GetSetting(ctx, syncKey(owner, category))
	if kernel.Is(err, kernel.KindNotFound) {
		return SyncedDoc{}, nil
	}
	if err != nil {
		return nil, err
	}
	// A document that no longer parses starts over empty rather than
	// blocking sync for good.
	doc := SyncedDoc{}
	if !json.Valid([]byte(raw)) {
		return doc, nil
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return SyncedDoc{}, kernel.Internal(err, "read synced settings")
	}
	return doc, nil
}

// MergeSynced keeps, for each key, the newer of the stored and the sent
// value, stores the result and returns it for the client to apply.
func (s *Service) MergeSynced(ctx context.Context, owner kernel.OwnerID, category string, in SyncedDoc) (SyncedDoc, error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	doc, err := s.Synced(ctx, owner, category)
	if err != nil {
		return nil, err
	}
	now := s.d.Clock.Now()
	latest := now.Add(maxSkew).UnixMilli()
	for k, v := range in {
		if k == "" || len(k) > 80 {
			return nil, kernel.Invalid("a synced setting's name must be 1-80 characters")
		}
		if v.T > latest {
			v.T = now.UnixMilli()
		}
		if old, ok := doc[k]; !ok || v.T > old.T {
			doc[k] = v
		}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, kernel.Internal(err, "encode synced settings")
	}
	if len(raw) > maxSyncedBytes {
		return nil, kernel.Invalid("synced %s settings are larger than %d KB", category, maxSyncedBytes>>10)
	}
	if err := s.d.Settings.SetSetting(ctx, syncKey(owner, category), string(raw)); err != nil {
		return nil, err
	}
	return doc, nil
}

// NewNotesFollowLevel reports whether the owner chose in a synced app that new
// notes follow the access level ("notes_start"). A value sent with time 0 is
// an app's default, which nobody chose.
func (s *Service) NewNotesFollowLevel(ctx context.Context, owner kernel.OwnerID) (bool, error) {
	doc, err := s.Synced(ctx, owner, "notes")
	if err != nil {
		return false, err
	}
	start := doc["notes_start"]
	return start.T > 0 && string(start.V) == `"level"`, nil
}

// ClearSynced deletes everything synced through this source ("Stop
// everywhere").
func (s *Service) ClearSynced(ctx context.Context, owner kernel.OwnerID) error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	for c := range SyncCategories {
		if err := s.d.Settings.SetSetting(ctx, syncKey(owner, c), "{}"); err != nil {
			return err
		}
	}
	return nil
}
