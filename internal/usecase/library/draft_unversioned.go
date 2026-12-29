package library

import (
	"sync"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// unversionedSaves remembers, for each draft, the last save that named no
// revision and the phone or browser it came from. Apps before 0.3.2 name
// none, so this is how the server knows that the text such an app is about
// to replace or publish is its own. After a restart nothing is known: one
// more text is set aside, and the app has to save again before it publishes.
type unversionedSaves struct {
	mu   sync.Mutex
	last map[draftKey]unversionedSave
	// moved has, by draft and client, the saves that ended up in another
	// draft or canvas than the app shows, and whether its user was told.
	moved map[draftKey]map[string]bool
}

// draftKey names a draft: two accounts can have one with the same id.
type draftKey struct {
	owner kernel.OwnerID
	id    string
}

func (d *Draft) key() draftKey { return draftKey{d.Owner, d.ID} }

type unversionedSave struct {
	client   string
	revision int64
}

// note records a save of d without a revision, from client; moved says that
// it went to another draft or canvas than the app named.
func (u *unversionedSaves) note(d *Draft, client string, moved bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.last == nil {
		u.last, u.moved = map[draftKey]unversionedSave{}, map[draftKey]map[string]bool{}
	}
	if _, known := u.moved[d.key()][client]; moved && !known {
		if u.moved[d.key()] == nil {
			u.moved[d.key()] = map[string]bool{}
		}
		u.moved[d.key()][client] = false
	}
	// Saves are noted after they commit, so an older one can come late. One that
	// changed nothing has the revision of the save before it.
	if u.last[d.key()].revision <= d.Revision {
		u.last[d.key()] = unversionedSave{client, d.Revision}
	}
}

// wrote reports whether what d holds is what client last saved.
func (u *unversionedSaves) wrote(d *Draft, client string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.last[d.key()] == unversionedSave{client, d.Revision}
}

// mayPublish refuses to publish d for client unless client saved exactly what
// it holds. It also refuses once when d is not what the app shows, so that
// its user hears where the text goes. Those apps save before every publish,
// so pressing Publish again is all it takes.
func (u *unversionedSaves) mayPublish(d *Draft, client string) error {
	if !u.wrote(d, client) {
		return kernel.Conflict("the draft was changed somewhere else, or the server restarted, since you saved it").
			WithFix("save your text again, then publish it: in the app, pressing Publish again does both")
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if told, moved := u.moved[d.key()][client]; !moved || told {
		return nil
	}
	u.moved[d.key()][client] = true
	if d.ArtifactID != "" {
		return kernel.Conflict("the draft you were editing was published or discarded somewhere else; your text is saved as a new draft").
			WithFix("check the note first, then press Publish again to publish your text as its next version")
	}
	return kernel.Conflict("what you were editing is gone or has another draft; your text is saved as a new note, not published yet").
		WithFix("press Publish again to publish it as a new note, for the agents that can read your new notes")
}

// forget drops a draft that is gone.
func (u *unversionedSaves) forget(d *Draft) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.last, d.key())
	delete(u.moved, d.key())
}
