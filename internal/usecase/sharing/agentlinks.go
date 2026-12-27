package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// What the owner sees and decides about agents publishing without asking.

// AgentPublishing is where agents may publish what they can open, and whether
// the owner still has to be told so after an update. Sources nothing can go
// to are left out.
func (s *Service) AgentPublishing(ctx context.Context, owner kernel.OwnerID) (AgentPublishing, error) {
	hosts, err := s.hosts(ctx, owner)
	if err != nil {
		return AgentPublishing{}, err
	}
	out := AgentPublishing{Hosts: []AgentPublishingHost{}}
	for i := range hosts {
		h := &hosts[i]
		if !h.Publishes || s.refused.has(h.Key) || s.checkHosted(h.URL) != nil {
			continue
		}
		out.On = out.On || h.AgentsMayPublish
		out.Notice = out.Notice || h.PublishNotice
		out.Hosts = append(out.Hosts, AgentPublishingHost{ID: h.ID, Name: h.Name, URL: h.URL, AgentsMayPublish: h.AgentsMayPublish})
	}
	return out, nil
}

// SeenAgentPublishing records that the owner saw the notice, on every device.
func (s *Service) SeenAgentPublishing(ctx context.Context, owner kernel.OwnerID) error {
	return s.d.Store.ClearPublishNotice(ctx, owner)
}

// AgentLinks lists the public links agents made that are still there, newest
// first, on sources that are not connected any more too.
func (s *Service) AgentLinks(ctx context.Context, owner kernel.OwnerID) (SentCopyList, error) {
	sent, err := s.d.Store.ListAgentLinks(ctx, owner)
	if err != nil {
		return SentCopyList{}, err
	}
	return s.sentWires(ctx, sent)
}

// sentWires are sent copies as the apps show them.
func (s *Service) sentWires(ctx context.Context, sent []sharingdomain.Sent) (SentCopyList, error) {
	out := SentCopyList{Copies: make([]SentCopy, 0, len(sent))}
	for i := range sent {
		w, err := s.sentWire(ctx, &sent[i], "")
		if err != nil {
			return SentCopyList{}, err
		}
		out.Copies = append(out.Copies, w)
	}
	return out, nil
}

// PublishedBy is the agent's link a copy.published event is about.
func (s *Service) PublishedBy(ctx context.Context, owner kernel.OwnerID, sentID string) (PublishedLink, error) {
	c, err := s.sent(ctx, owner, sentID)
	if err != nil {
		return PublishedLink{}, err
	}
	if c.Removed() || c.TakenDown || s.linkDown(c.Link) {
		return PublishedLink{}, kernel.NotFound("the public link is no longer available")
	}
	return PublishedLink{Agent: c.SentBy, MachineID: c.MachineID, Sync: c.Sync == sharingdomain.SyncAuto}, nil
}
