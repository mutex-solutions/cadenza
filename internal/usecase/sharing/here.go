package sharing

import (
	"context"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Public links on this server: a Public server is also where its
// own people publish, so someone who only uses Cadenza Hosted can make a
// public link. This server is a share host like any other, named after its
// address ("Cadenza Hosted" on the hosted service), whose calls go straight
// to this server's receiving side instead of over the network.

// remote is the Remote that reaches a host: this server's own receiving
// side when the host is this server.
func (s *Service) remote(c Conn) Remote {
	if s.isHere(c.URL) {
		return here{s}
	}
	return s.d.Remote
}

func (s *Service) isHere(url string) bool {
	return s.d.BaseURL != "" && strings.TrimRight(url, "/") == strings.TrimRight(s.d.BaseURL, "/")
}

func (s *Service) publicMode() bool { return s.d.Accounts != nil && s.d.Accounts.Public() }

// canPublishHere is whether pages can be published on this server: it is Public,
// and others can reach its address.
func (s *Service) canPublishHere() bool {
	_, err := sharingdomain.HostURL(s.d.BaseURL, s.d.AllowLoopback)
	return err == nil && s.publicMode()
}

func (s *Service) requirePublic() error {
	if !s.publicMode() {
		return kernel.Conflict("this server is in Local mode, so its links are private").
			WithFix("connect a Public source, such as Cadenza Hosted, to make public pages")
	}
	return nil
}

// withHere lists the owner's sources. A Public server is one from the start,
// so an agent can ask to publish there before the owner has made a page.
// A source its owner removed is left out.
func (s *Service) withHere(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Host, error) {
	hosts, err := s.d.Store.ListShareHosts(ctx, owner)
	if err != nil || !s.canPublishHere() || slices.ContainsFunc(hosts, func(h sharingdomain.Host) bool { return s.isHere(h.URL) }) {
		return hosts, err
	}
	h, err := s.addHere(ctx, owner, false)
	if err != nil {
		return hosts, err
	}
	if h != nil {
		hosts = append(hosts, *h)
	}
	return hosts, nil
}

func hereRemovedKey(owner kernel.OwnerID) string { return "share_here_removed:" + string(owner) }

func (s *Service) hereKeyLabel() string {
	return kernel.ClipChars(hostName(s.d.BaseURL), sharingdomain.MaxHostKeyLabel)
}

// hereRemoved is whether the owner removed this server from their sources.
// Earlier versions kept no note of it, but left the key they had made for it.
func (s *Service) hereRemoved(ctx context.Context, r Repo, owner kernel.OwnerID) (bool, error) {
	_, err := r.GetSetting(ctx, hereRemovedKey(owner))
	if !kernel.Is(err, kernel.KindNotFound) {
		return err == nil, err
	}
	keys, err := r.ListHostKeys(ctx, owner)
	own := s.hereKeyLabel()
	return slices.ContainsFunc(keys, func(k sharingdomain.HostKey) bool { return k.Label == own }), err
}

// PublishHere makes sure the owner can publish public links on this server:
// it adds this server as a share host (with a key only it holds) once, also
// after they removed it, and returns it.
func (s *Service) PublishHere(ctx context.Context, owner kernel.OwnerID) (ShareHost, error) {
	if err := s.requirePublic(); err != nil {
		return ShareHost{}, err
	}
	list, err := s.Hosts(ctx, owner)
	if err != nil {
		return ShareHost{}, err
	}
	for _, h := range list.Hosts {
		if s.isHere(h.URL) {
			return h, nil
		}
	}
	h, err := s.addHere(ctx, owner, true)
	if err != nil {
		return ShareHost{}, err
	}
	return s.hostView(h, nil), nil
}

// addHere returns the existing source or creates it. Only an explicit
// PublishHere restores a source the owner removed.
func (s *Service) addHere(ctx context.Context, owner kernel.OwnerID, explicit bool) (*sharingdomain.Host, error) {
	var h *sharingdomain.Host
	var removalErr error
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		if err := lockThere(ctx, r, owner); err != nil {
			return err
		}
		hosts, err := r.ListShareHosts(ctx, owner)
		if err != nil {
			return err
		}
		for i := range hosts {
			if s.isHere(hosts[i].URL) {
				h = &hosts[i]
				return nil
			}
		}
		// A key means removal only if its source is still absent under the lock.
		if !explicit {
			var removed bool
			removed, removalErr = s.hereRemoved(ctx, r, owner)
			if removalErr != nil || removed {
				return removalErr
			}
		}
		// Only an explicit restoration can allow agents to publish without asking.
		mayPublish := explicit && !slices.ContainsFunc(hosts, func(h sharingdomain.Host) bool { return !h.AgentsMayPublish })
		h, err = s.createHere(ctx, r, owner, mayPublish)
		return err
	})
	if err != nil && !explicit && removalErr == nil {
		// A failed addition leaves the other sources usable.
		s.log.WarnContext(ctx, "adding this server as a source", "error", err)
		return nil, nil
	}
	return h, err
}

func (s *Service) createHere(ctx context.Context, r Repo, owner kernel.OwnerID, agentsMayPublish bool) (*sharingdomain.Host, error) {
	name, now := kernel.ClipChars(hostName(s.d.BaseURL), 40), s.d.Clock.Now()
	k, secret, err := sharingdomain.NewHostKey(owner, s.hereKeyLabel(), now)
	if err != nil {
		return nil, err
	}
	h, err := sharingdomain.NewHost(owner, name, s.d.BaseURL, secret, now, s.d.AllowLoopback)
	if err != nil {
		return nil, err
	}
	h.AgentsMayPublish = agentsMayPublish
	if err := r.CreateHostKey(ctx, k); err != nil {
		return nil, err
	}
	return h, r.CreateShareHost(ctx, h)
}

type here struct{ s *Service }

func (h here) Upload(context.Context, Conn, []FileSource) (bool, error) {
	return true, nil // the files are this owner's, already here
}

func (h here) Create(ctx context.Context, c Conn, in IncomingCopy) (IncomingCopyOutput, error) {
	k, err := h.s.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return IncomingCopyOutput{}, err
	}
	return h.s.Receive(ctx, k, in)
}

func (h here) Update(ctx context.Context, c Conn, id string, in IncomingCopy) (IncomingCopyOutput, error) {
	k, err := h.s.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return IncomingCopyOutput{}, err
	}
	return h.s.ReceiveUpdate(ctx, k, id, in)
}

func (h here) Can(context.Context, Conn) (ShareHostCan, error) { return h.s.can(), nil }

func (h here) SetPage(ctx context.Context, c Conn, id string, in IncomingCopySet) (IncomingCopyOutput, error) {
	k, err := h.s.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return IncomingCopyOutput{}, err
	}
	return h.s.ReceiveSet(ctx, k, id, in)
}

func (h here) TellPage(ctx context.Context, c Conn, id string, in PageTellInput) (PageTold, error) {
	k, err := h.s.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return PageTold{}, err
	}
	return h.s.receiveTell(ctx, k, id, in, c.localSender)
}

func (h here) Readers(ctx context.Context, c Conn, id, after string) (CopyReaders, error) {
	k, err := h.s.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return CopyReaders{}, err
	}
	return h.s.ReceiveReaders(ctx, k, id, after)
}

func (h here) TakeOut(ctx context.Context, c Conn, id, person string) error {
	k, err := h.s.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return err
	}
	return h.s.ReceiveTakeOut(ctx, k, id, person)
}

func (h here) Remove(ctx context.Context, c Conn, id string) error {
	k, err := h.s.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return err
	}
	return h.s.ReceiveRemove(ctx, k, id)
}
