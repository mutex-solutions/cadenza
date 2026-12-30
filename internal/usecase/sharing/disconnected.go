package sharing

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Sources that disconnected this server. A source never tells: it refuses the
// key the next time it is used, so every call to one is listened to. What was
// heard is kept in memory; after a restart the next call hears it again.

const (
	// askEvery is how often a source listed twice is asked whether it still
	// takes its key.
	askEvery = time.Minute
	// askTimeout bounds the asking, so a source that is down never holds the
	// list up for long.
	askTimeout = 3 * time.Second
)

// refusals are the keys their sources no longer take.
type refusals struct {
	mu    sync.Mutex
	keys  map[string]bool
	asked map[string]time.Time
}

func newRefusals() *refusals {
	return &refusals{keys: map[string]bool{}, asked: map[string]time.Time{}}
}

func (r *refusals) has(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.keys[key]
}

// hear learns from how a call with key went. An error that is not about the
// key says nothing.
func (r *refusals) hear(key string, err error) {
	var refused *KeyRefused
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case err == nil:
		delete(r.keys, key)
	case errors.As(err, &refused):
		r.keys[key] = true
	}
}

// due reports whether key is to be asked about now, and counts it as asked.
func (r *refusals) due(key string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if last, ok := r.asked[key]; r.keys[key] || ok && now.Before(last.Add(askEvery)) {
		return false
	}
	r.asked[key] = now
	return true
}

// listening is a Remote that learns from every answer whether the source
// still takes the key.
type listening struct {
	Remote
	heard *refusals
}

func (l listening) Upload(ctx context.Context, c Conn, files []FileSource) (bool, error) {
	keepsIDs, err := l.Remote.Upload(ctx, c, files)
	l.heard.hear(c.Key, err)
	return keepsIDs, err
}

func (l listening) Create(ctx context.Context, c Conn, in IncomingCopy) (IncomingCopyOutput, error) {
	out, err := l.Remote.Create(ctx, c, in)
	l.heard.hear(c.Key, err)
	return out, err
}

func (l listening) Update(ctx context.Context, c Conn, id string, in IncomingCopy) (IncomingCopyOutput, error) {
	out, err := l.Remote.Update(ctx, c, id, in)
	l.heard.hear(c.Key, err)
	return out, err
}

func (l listening) Can(ctx context.Context, c Conn) (ShareHostCan, error) {
	r, ok := l.Remote.(PageRemote)
	if !ok {
		return ShareHostCan{}, nil
	}
	can, err := r.Can(ctx, c)
	l.heard.hear(c.Key, err)
	return can, err
}

func (l listening) SetPage(ctx context.Context, c Conn, id string, in IncomingCopySet) (IncomingCopyOutput, error) {
	r, ok := l.Remote.(PageRemote)
	if !ok {
		return IncomingCopyOutput{}, kernel.Unavailable("the source can't set pages")
	}
	out, err := r.SetPage(ctx, c, id, in)
	l.heard.hear(c.Key, err)
	return out, err
}

func (l listening) TellPage(ctx context.Context, c Conn, id string, in PageTellInput) (PageTold, error) {
	r, ok := l.Remote.(PageRemote)
	if !ok {
		return PageTold{}, kernel.Unavailable("the source can't tell people about a page")
	}
	out, err := r.TellPage(ctx, c, id, in)
	l.heard.hear(c.Key, err)
	return out, err
}

func (l listening) Readers(ctx context.Context, c Conn, id, after string) (CopyReaders, error) {
	r, ok := l.Remote.(LinkRemote)
	if !ok {
		return CopyReaders{}, kernel.Unavailable("the source can't say who accepted a copy")
	}
	out, err := r.Readers(ctx, c, id, after)
	l.heard.hear(c.Key, err)
	return out, err
}

func (l listening) TakeOut(ctx context.Context, c Conn, id, person string) error {
	r, ok := l.Remote.(LinkRemote)
	if !ok {
		return kernel.Unavailable("the source can't take a copy from one person")
	}
	err := r.TakeOut(ctx, c, id, person)
	l.heard.hear(c.Key, err)
	return err
}

func (l listening) Remove(ctx context.Context, c Conn, id string) error {
	err := l.Remote.Remove(ctx, c, id)
	l.heard.hear(c.Key, err)
	return err
}

// hosts lists the owner's sources, a Public server itself among them, the
// disconnected ones last. Two at one address stay two: they may be two
// accounts there.
func (s *Service) hosts(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Host, error) {
	hosts, err := s.withHere(ctx, owner)
	if err != nil {
		return nil, err
	}
	s.askTwins(ctx, hosts)
	slices.SortStableFunc(hosts, func(a, b sharingdomain.Host) int {
		switch dead := s.refused.has(a.Key); {
		case dead == s.refused.has(b.Key):
			return 0
		case dead:
			return 1
		}
		return -1
	})
	return hosts, nil
}

// askTwins asks each source listed more than once whether it still takes its
// key: a source connected again after it disconnected this server leaves its
// old entry behind.
func (s *Service) askTwins(ctx context.Context, hosts []sharingdomain.Host) {
	at := map[string]int{}
	for i := range hosts {
		at[hosts[i].URL]++
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	for i := range hosts {
		h := &hosts[i]
		if at[h.URL] < 2 || s.isHere(h.URL) || s.checkHosted(h.URL) != nil || !s.refused.due(h.Key, s.d.Clock.Now()) {
			continue
		}
		// Offering no files changes nothing there: the source checks the key
		// before it answers the empty list.
		conn := Conn{URL: h.URL, Key: h.Key}
		if _, err := s.remote(conn).Upload(s.automatic(ctx, h.Owner), conn, nil); err != nil {
			s.log.DebugContext(ctx, "asking a source whether it is still connected", "host", h.ID, "error", err)
		}
	}
}
