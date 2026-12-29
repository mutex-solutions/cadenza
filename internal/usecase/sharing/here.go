package sharing

import (
	"context"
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
	return listening{Remote: s.d.Remote, heard: s.refused}
}

func (s *Service) isHere(url string) bool {
	return s.d.BaseURL != "" && strings.TrimRight(url, "/") == strings.TrimRight(s.d.BaseURL, "/")
}

func (s *Service) publicMode() bool { return s.d.Accounts != nil && s.d.Accounts.Public() }

func (s *Service) requirePublic() error {
	if !s.publicMode() {
		return kernel.Conflict("this server is in Local mode, so its links are private").
			WithFix("connect a Public source, such as Cadenza Hosted, to make public pages")
	}
	return nil
}

// PublishHere makes sure the owner can publish public links on this server:
// it adds this server as a share host (with a key only it holds) once, and
// returns it.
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
	return s.addHere(ctx, owner)
}

// addHere adds this server as a source of owner's, with its key, unless another
// call did since.
func (s *Service) addHere(ctx context.Context, owner kernel.OwnerID) (ShareHost, error) {
	name, now := hostName(s.d.BaseURL), s.d.Clock.Now()
	k, secret, err := sharingdomain.NewHostKey(owner, name, now)
	if err != nil {
		return ShareHost{}, err
	}
	h, err := sharingdomain.NewHost(owner, name, s.d.BaseURL, secret, now, s.d.AllowLoopback)
	if err != nil {
		return ShareHost{}, err
	}
	err = s.d.Store.InTx(ctx, func(r Repo) error {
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
		if err := r.CreateHostKey(ctx, k); err != nil {
			return err
		}
		return r.CreateShareHost(ctx, h)
	})
	if err != nil {
		return ShareHost{}, err
	}
	return s.hostView(h, nil), nil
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
