package files

import (
	"hash/fnv"
	"sort"
	"sync"
)

// shaStripeCount is the number of mutex stripes; callers lock at most this
// many different mutexes at once.
const shaStripeCount = 64

// shaLocks keeps deleting a file's bytes and recording someone's copy of
// them apart: without it a sweep can find no holder, an upload record the
// bytes as there, and the sweep then delete them, leaving a record (and an
// artifact) with no bytes. One server process uses a database at a time
// (https://mutex.solutions/docs/cadenza/reference/limits/), so a lock in memory is enough.
type shaLocks struct {
	stripes [shaStripeCount]sync.Mutex
}

func (l *shaLocks) stripe(sha string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(sha))
	return int(h.Sum32() % uint32(shaStripeCount))
}

func (l *shaLocks) lock(sha string) func() {
	m := &l.stripes[l.stripe(sha)]
	m.Lock()
	return m.Unlock
}

// lockAll locks the stripe of every distinct sha in shas, in stripe order,
// so two operations sharing hashes cannot deadlock and a hash that shares a
// stripe with another is locked only once. It returns its unlock.
func (l *shaLocks) lockAll(shas []string) func() {
	stripes := l.indices(shas)
	for _, i := range stripes {
		l.stripes[i].Lock()
	}
	return func() {
		for i := len(stripes) - 1; i >= 0; i-- {
			l.stripes[stripes[i]].Unlock()
		}
	}
}

func (l *shaLocks) indices(shas []string) []int {
	seen := make(map[int]struct{}, min(len(shas), shaStripeCount))
	stripes := make([]int, 0, min(len(shas), shaStripeCount))
	for _, sha := range shas {
		i := l.stripe(sha)
		if _, ok := seen[i]; ok {
			continue
		}
		seen[i] = struct{}{}
		stripes = append(stripes, i)
	}
	sort.Ints(stripes)
	return stripes
}
