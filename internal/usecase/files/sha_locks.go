package files

import (
	"hash/fnv"
	"sync"
)

// shaLocks keeps deleting a file's bytes and recording someone's copy of
// them apart: without it a sweep can find no holder, an upload record the
// bytes as there, and the sweep then delete them, leaving a record (and an
// artifact) with no bytes. One server process uses a database at a time
// (docs/limits.md), so a lock in memory is enough.
type shaLocks struct {
	stripes [64]sync.Mutex
}

// lock locks sha's stripe and returns its unlock.
func (l *shaLocks) lock(sha string) func() {
	h := fnv.New32a()
	_, _ = h.Write([]byte(sha))
	m := &l.stripes[h.Sum32()%uint32(len(l.stripes))]
	m.Lock()
	return m.Unlock
}
