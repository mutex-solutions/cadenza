package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
)

// AddHost adds a share host. Its key was made on the host.
func (s *Service) AddHost(ctx context.Context, owner kernel.OwnerID, in ShareHostInput) (ShareHost, error) {
	h, err := sharingdomain.NewHost(owner, textform.Compose(in.Name), in.URL, in.Key, s.d.Clock.Now(), s.d.AllowLoopback)
	if err != nil {
		return ShareHost{}, err
	}
	if err := s.checkHosted(h.URL); err != nil {
		return ShareHost{}, err
	}
	// Count and add under the same account lock as adding this server.
	err = s.d.Store.InTx(ctx, func(r Repo) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		return r.CreateShareHost(ctx, h)
	})
	if err != nil {
		return ShareHost{}, err
	}
	return s.hostView(h, nil), nil
}

// SetHost changes a host's name, key or switches. With another key the host
// gets another id (replaceHost).
func (s *Service) SetHost(ctx context.Context, owner kernel.OwnerID, id string, in ShareHostSettings) (ShareHost, error) {
	defer s.followHosts(owner)()
	var h *sharingdomain.Host
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		// The lock keeps a publish from starting with the key replaced here.
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		var err error
		if h, err = s.host(ctx, r, owner, id); err != nil {
			return err
		}
		old := h.ID
		in.Name = textform.Name(in.Name)
		if err := h.Apply(sharingdomain.HostChange(in)); err != nil {
			return err
		}
		if h.ID != old {
			return s.replaceHost(ctx, r, rec, old, h)
		}
		return r.UpdateShareHost(ctx, h)
	})
	if err != nil {
		return ShareHost{}, err
	}
	return s.hostView(h, nil), nil
}

// RemoveHost forgets a host. The copies on it stay: they are the
// host's now, removed only by their own action. This server itself stays
// forgotten until the owner publishes on it again.
func (s *Service) RemoveHost(ctx context.Context, owner kernel.OwnerID, id string) error {
	return s.d.Store.InTx(ctx, func(r Repo) error {
		h, err := s.host(ctx, r, owner, id)
		if err != nil {
			return err
		}
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		if s.isHere(h.URL) {
			if err := r.SetSetting(ctx, hereRemovedKey(owner), "1"); err != nil {
				return err
			}
		}
		return r.DeleteShareHost(ctx, owner, id)
	})
}

// Hosts lists the share hosts with the copies sent to each.
func (s *Service) Hosts(ctx context.Context, owner kernel.OwnerID) (ShareHostList, error) {
	hosts, err := s.hosts(ctx, owner)
	if err != nil {
		return ShareHostList{}, err
	}
	sent, err := s.d.Store.ListActiveSent(ctx, owner, "")
	if err != nil {
		return ShareHostList{}, err
	}
	out := ShareHostList{Hosts: make([]ShareHost, 0, len(hosts))}
	for i := range hosts {
		var copies []SentCopy
		for j := range sent {
			if sent[j].HostID == hosts[i].ID {
				w, err := s.sentWire(ctx, &sent[j], hosts[i].Name)
				if err != nil {
					return ShareHostList{}, err
				}
				copies = append(copies, w)
			}
		}
		out.Hosts = append(out.Hosts, s.hostView(&hosts[i], copies))
	}
	return out, nil
}

// AgentHosts is `cadenza hosts`: names and addresses, nothing else. A source
// that disconnected this server is left out: nothing can go there.
func (s *Service) AgentHosts(ctx context.Context, owner kernel.OwnerID) (AgentHostList, error) {
	hosts, err := s.hosts(ctx, owner)
	if err != nil {
		return AgentHostList{}, err
	}
	out := AgentHostList{Hosts: make([]AgentHost, 0, len(hosts))}
	for _, h := range hosts {
		if s.refused.has(h.Key) {
			continue
		}
		// A source switched off publishes for nobody, agents included.
		out.Hosts = append(out.Hosts, AgentHost{Name: h.Name, URL: h.URL, AgentsMayPublish: h.AgentsMayPublish && h.Publishes})
	}
	return out, nil
}

func (s *Service) host(ctx context.Context, r Repo, owner kernel.OwnerID, id string) (*sharingdomain.Host, error) {
	h, err := r.GetShareHost(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.NotFound("that source is not connected any more").WithFix("pick one from Settings → Sharing")
	}
	return h, err
}

// hostNamed finds a host by its name or address, as agents give it: a
// connected one before one of the same name that disconnected this server.
func (s *Service) hostNamed(ctx context.Context, owner kernel.OwnerID, name string) (*sharingdomain.Host, error) {
	hosts, err := s.hosts(ctx, owner)
	if err != nil {
		return nil, err
	}
	for i := range hosts {
		if !hosts[i].Named(name) && !hosts[i].Named(textform.Compose(name)) {
			continue
		}
		if s.refused.has(hosts[i].Key) {
			return nil, kernel.Forbidden("%s disconnected this server, so nothing can be sent there", hosts[i].Name).
				WithFix("ask your human to connect it again in Settings → Sharing")
		}
		return &hosts[i], nil
	}
	return nil, kernel.NotFound("no share host is called %q", name).WithFix("run `cadenza hosts` to see the names")
}
