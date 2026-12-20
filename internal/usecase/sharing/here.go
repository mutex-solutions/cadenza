package sharing

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Public links on this server (round 1): a Public server is also where its
// own people publish, so someone who only uses Cadenza Hosted can make a
// public link. "This server" is a share host like any other, whose calls go
// straight to this server's receiving side instead of over the network.

// HereName is how the share host that is this server is called.
const HereName = "This server"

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

// PublishHere makes sure the owner can publish public links on this server:
// it adds this server as a share host (with a key only it holds) once, and
// returns it.
func (s *Service) PublishHere(ctx context.Context, owner kernel.OwnerID) (ShareHost, error) {
	if s.d.Accounts == nil || !s.d.Accounts.Public() {
		return ShareHost{}, kernel.Conflict("this server is in Local mode, so its links are private").
			WithFix("connect a Public source, such as Cadenza Hosted, to make public links")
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
	key, err := s.AddHostKey(ctx, owner, HereName)
	if err != nil {
		return ShareHost{}, err
	}
	h, err := s.AddHost(ctx, owner, ShareHostInput{Name: HereName, URL: s.d.BaseURL, Key: key.Key})
	if err != nil {
		return ShareHost{}, err
	}
	return s.SetHost(ctx, owner, h.ID, ShareHostSettings{Publishes: ptr(true)})
}

// here is this server's receiving side as a Remote.
type here struct{ s *Service }

func (h here) Upload(context.Context, Conn, []FileSource) error {
	return nil // the files are this owner's, already here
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

func (h here) Remove(ctx context.Context, c Conn, id string) error {
	k, err := h.s.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return err
	}
	return h.s.ReceiveRemove(ctx, k, id)
}
