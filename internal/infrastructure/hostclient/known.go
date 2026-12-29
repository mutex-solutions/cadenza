package hostclient

import "sync"

// maxKnownPlaces is how many sources' places are remembered, and
// maxKnownLength how long one's may be together: anybody signed in can type an
// address, and an answer can be long.
const (
	maxKnownPlaces = 256
	maxKnownLength = 4 << 10
)

// knownPlaces remembers, until the server stops, where each source said last
// that its links point.
type knownPlaces struct {
	mu sync.Mutex
	by map[string]*linkPlaces // by API address; nil for a source from before servers said so
}

// last is what the source at api said last; ok is false when it never did.
func (k *knownPlaces) last(api string) (p *linkPlaces, ok bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	p, ok = k.by[api]
	return p, ok
}

func (k *knownPlaces) keep(api string, p *linkPlaces) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.by == nil {
		k.by = map[string]*linkPlaces{}
	}
	delete(k.by, api)
	if p.length() > maxKnownLength {
		return
	}
	for other := range k.by { // any one makes room: it is asked again when needed
		if len(k.by) < maxKnownPlaces {
			break
		}
		delete(k.by, other)
	}
	k.by[api] = p
}

func (p *linkPlaces) length() int {
	n := 0
	if p != nil {
		for _, places := range [][]string{p.Files, p.Pages} {
			for _, at := range places {
				n += len(at) + 16 // and what an empty one takes
			}
		}
	}
	return n
}
