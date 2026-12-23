package library

import "sync"

// unversionedSaves remembers, for each draft, the last save that named no
// revision and the phone or browser it came from. Apps before 0.3.2 name
// none, so this is how the server knows that the text such an app is about
// to replace is its own. Forgotten on a restart, which only means that one
// more text is set aside.
type unversionedSaves struct {
	mu   sync.Mutex
	last map[string]unversionedSave
}

type unversionedSave struct {
	client   string
	revision int64
}

// note records a save of d without a revision, from client.
func (u *unversionedSaves) note(d *Draft, client string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.last == nil {
		u.last = map[string]unversionedSave{}
	}
	// Saves are noted after they commit, so an older one can come late.
	if u.last[d.ID].revision < d.Revision {
		u.last[d.ID] = unversionedSave{client, d.Revision}
	}
}

// wrote reports whether what d holds is what client last saved.
func (u *unversionedSaves) wrote(d *Draft, client string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.last[d.ID] == unversionedSave{client, d.Revision}
}

// overtaken reports whether client saved d and someone else saved it since.
func (u *unversionedSaves) overtaken(d *Draft, client string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	l, ok := u.last[d.ID]
	return ok && l.client == client && l.revision < d.Revision
}

// forget drops a draft that is gone.
func (u *unversionedSaves) forget(id string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.last, id)
}
