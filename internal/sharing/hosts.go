package sharing

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// AddHost adds a share host (R25). Its key was made on the host.
func (s *Service) AddHost(ctx context.Context, owner kernel.OwnerID, in spec.ShareHostInput) (spec.ShareHost, error) {
	h, err := NewHost(owner, in, s.clock.Now())
	if err != nil {
		return spec.ShareHost{}, err
	}
	if err := s.store.CreateShareHost(ctx, h); err != nil {
		return spec.ShareHost{}, err
	}
	return hostWire(h, nil), nil
}

// SetHost changes a host's name, key or switches.
func (s *Service) SetHost(ctx context.Context, owner kernel.OwnerID, id string, in spec.ShareHostSettings) (spec.ShareHost, error) {
	h, err := s.host(ctx, s.store, owner, id)
	if err != nil {
		return spec.ShareHost{}, err
	}
	if err := h.Apply(in); err != nil {
		return spec.ShareHost{}, err
	}
	if err := s.store.UpdateShareHost(ctx, h); err != nil {
		return spec.ShareHost{}, err
	}
	return hostWire(h, nil), nil
}

// RemoveHost forgets a host. The copies on it stay (R27): they are the
// host's now, removed only by their own action.
func (s *Service) RemoveHost(ctx context.Context, owner kernel.OwnerID, id string) error {
	if _, err := s.host(ctx, s.store, owner, id); err != nil {
		return err
	}
	return s.store.DeleteShareHost(ctx, owner, id)
}

// Hosts lists the share hosts with the copies sent to each (R30, R96).
func (s *Service) Hosts(ctx context.Context, owner kernel.OwnerID) (spec.ShareHostList, error) {
	hosts, err := s.store.ListShareHosts(ctx, owner)
	if err != nil {
		return spec.ShareHostList{}, err
	}
	sent, err := s.store.ListSent(ctx, owner, "")
	if err != nil {
		return spec.ShareHostList{}, err
	}
	out := spec.ShareHostList{Hosts: make([]spec.ShareHost, 0, len(hosts))}
	for i := range hosts {
		var copies []spec.SentCopy
		for j := range sent {
			if sent[j].HostID == hosts[i].ID && !sent[j].Removed() {
				w, err := s.sentWire(ctx, &sent[j], hosts[i].Name)
				if err != nil {
					return spec.ShareHostList{}, err
				}
				copies = append(copies, w)
			}
		}
		out.Hosts = append(out.Hosts, hostWire(&hosts[i], copies))
	}
	return out, nil
}

// AgentHosts is `cadenza hosts`: names and addresses, nothing else (R29).
func (s *Service) AgentHosts(ctx context.Context, owner kernel.OwnerID) (spec.AgentHostList, error) {
	hosts, err := s.store.ListShareHosts(ctx, owner)
	if err != nil {
		return spec.AgentHostList{}, err
	}
	out := spec.AgentHostList{Hosts: make([]spec.AgentHost, 0, len(hosts))}
	for _, h := range hosts {
		out.Hosts = append(out.Hosts, spec.AgentHost{Name: h.Name, URL: h.URL, AgentsMayPublish: h.AgentsMayPublish})
	}
	return out, nil
}

func (s *Service) host(ctx context.Context, r Repo, owner kernel.OwnerID, id string) (*Host, error) {
	h, err := r.GetShareHost(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.NotFound("share host %s not found", id).WithFix("pick a host from Settings → Sources")
	}
	return h, err
}

// hostNamed finds a host by its name or address, as agents give it.
func (s *Service) hostNamed(ctx context.Context, owner kernel.OwnerID, name string) (*Host, error) {
	hosts, err := s.store.ListShareHosts(ctx, owner)
	if err != nil {
		return nil, err
	}
	for i := range hosts {
		if strings.EqualFold(hosts[i].Name, name) || hosts[i].URL == name || hosts[i].ID == name {
			return &hosts[i], nil
		}
	}
	return nil, kernel.NotFound("no share host is called %q", name).WithFix("run `cadenza hosts` to see the names")
}

func hostWire(h *Host, copies []spec.SentCopy) spec.ShareHost {
	if copies == nil {
		copies = []spec.SentCopy{}
	}
	return spec.ShareHost{ID: h.ID, Name: h.Name, URL: h.URL, AgentsMayPublish: h.AgentsMayPublish, Publishes: h.Publishes,
		Copies: copies, CreatedAt: kernel.Millis(h.CreatedAt)}
}
