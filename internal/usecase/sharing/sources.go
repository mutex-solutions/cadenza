package sharing

import (
	"context"
	"errors"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// sources is the only way out. Keep the underlying ports named, not
// embedded: a new method must go through askSource too.
type sources struct {
	service   *Service
	checks    sourceChecks
	remote    listening
	connector Connector
	names     NameReader
	links     LinkChecker
}

func (s *Service) wrapSources() {
	d := &s.d
	r := &sources{service: s, remote: listening{Remote: d.Remote, heard: s.refused}, connector: d.Connector, names: d.NameReader, links: d.LinkChecker}
	d.Remote = r
	if d.Connector != nil {
		d.Connector = r
	}
	if d.NameReader != nil {
		d.NameReader = r
	}
	if d.LinkChecker != nil {
		d.LinkChecker = r
	}
}

func askSource[T any](ctx context.Context, r *sources, url string, call func() (T, error)) (T, error) {
	return askSourceFor(ctx, r, url, false, call)
}

func askSourceFor[T any](ctx context.Context, r *sources, url string, canClose bool, call func() (T, error)) (T, error) {
	var zero T
	a, ok := ctx.Value(actionKey{}).(*sourceAction)
	if !ok || a.service != r.service {
		return zero, kernel.Unavailable("no account for this question to a source")
	}
	if a.scheduled {
		return call()
	}
	s := r.service
	address := sourceAddress{a.owner, strings.ToLower(hostOf(url))}
	if a.automatic {
		done, err := r.checks.wait(ctx, address, s.d.Clock)
		if err != nil {
			return zero, err
		}
		defer done()
		leave, err := s.checks.enter(ctx, a.owner, false)
		if err != nil {
			return zero, err
		}
		defer leave()
	} else {
		lane := &s.asking
		if a.kind == closingAsk {
			if !canClose {
				return zero, kernel.Unavailable("this question cannot close a page or take a copy back")
			}
			lane = &s.closing
		}
		a.once.Do(func() { a.leave, a.err = lane.enter(ctx, a.owner, a.kind == agentAsk) })
		if a.err != nil {
			return zero, a.err
		}
	}
	out, err := call()
	// Refusing a key or an empty upload is still an answer. Closing
	// the page before it got an answer says nothing about the source.
	if !errors.Is(ctx.Err(), context.Canceled) {
		away := kernel.Is(err, kernel.KindUnavailable) || errors.Is(err, context.DeadlineExceeded)
		r.checks.heard(address, !away, s.d.Clock.Now())
	}
	return out, err
}

func (r *sources) Upload(ctx context.Context, c Conn, files []FileSource) (keepsIDs bool, err error) {
	return askSource(ctx, r, c.URL, func() (keepsIDs bool, err error) { return r.remote.Upload(ctx, c, files) })
}

func (r *sources) Create(ctx context.Context, c Conn, in IncomingCopy) (IncomingCopyOutput, error) {
	return askSource(ctx, r, c.URL, func() (IncomingCopyOutput, error) { return r.remote.Create(ctx, c, in) })
}

func (r *sources) Update(ctx context.Context, c Conn, id string, in IncomingCopy) (IncomingCopyOutput, error) {
	return askSource(ctx, r, c.URL, func() (IncomingCopyOutput, error) { return r.remote.Update(ctx, c, id, in) })
}

func (r *sources) Remove(ctx context.Context, c Conn, id string) error {
	_, err := askSourceFor(ctx, r, c.URL, true, func() (struct{}, error) { return struct{}{}, r.remote.Remove(ctx, c, id) })
	return err
}

func (r *sources) Can(ctx context.Context, c Conn) (ShareHostCan, error) {
	return askSource(ctx, r, c.URL, func() (ShareHostCan, error) { return r.remote.Can(ctx, c) })
}

func (r *sources) SetPage(ctx context.Context, c Conn, id string, in IncomingCopySet) (IncomingCopyOutput, error) {
	return askSourceFor(ctx, r, c.URL, true, func() (IncomingCopyOutput, error) { return r.remote.SetPage(ctx, c, id, in) })
}

func (r *sources) TellPage(ctx context.Context, c Conn, id string, in PageTellInput) (PageTold, error) {
	return askSource(ctx, r, c.URL, func() (PageTold, error) { return r.remote.TellPage(ctx, c, id, in) })
}

func (r *sources) Readers(ctx context.Context, c Conn, id, after string) (CopyReaders, error) {
	return askSource(ctx, r, c.URL, func() (CopyReaders, error) { return r.remote.Readers(ctx, c, id, after) })
}

func (r *sources) TakeOut(ctx context.Context, c Conn, id, person string) error {
	_, err := askSourceFor(ctx, r, c.URL, true, func() (struct{}, error) { return struct{}{}, r.remote.TakeOut(ctx, c, id, person) })
	return err
}

func (r *sources) SourceHandle(ctx context.Context, c Conn) (SourceHandle, error) {
	return askSource(ctx, r, c.URL, func() (SourceHandle, error) { return r.names.SourceHandle(ctx, c) })
}

func (r *sources) CheckLink(ctx context.Context, link, copyID string) (LinkState, error) {
	return askSource(ctx, r, link, func() (LinkState, error) { return r.links.CheckLink(ctx, link, copyID) })
}

func (r *sources) ResolveAPI(ctx context.Context, webURL string) (string, error) {
	return askSource(ctx, r, webURL, func() (string, error) { return r.connector.ResolveAPI(ctx, webURL) })
}

func (r *sources) RequestConnection(ctx context.Context, apiURL, name string) (ConnectionRequestOutput, error) {
	return askSource(ctx, r, apiURL, func() (ConnectionRequestOutput, error) { return r.connector.RequestConnection(ctx, apiURL, name) })
}

func (r *sources) PollConnection(ctx context.Context, apiURL, id, secret string) (ConnectionPollOutput, error) {
	return askSource(ctx, r, apiURL, func() (ConnectionPollOutput, error) { return r.connector.PollConnection(ctx, apiURL, id, secret) })
}
