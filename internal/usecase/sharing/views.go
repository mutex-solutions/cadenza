package sharing

import (
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
)

// hostView is a host as the apps show it, with the copies sent there.
func (s *Service) hostView(h *sharingdomain.Host, copies []SentCopy) ShareHost {
	if copies == nil {
		copies = []SentCopy{}
	}
	return ShareHost{Here: s.isHere(h.URL), ID: h.ID, Name: h.Name, URL: h.URL, AgentsMayPublish: h.AgentsMayPublish, Publishes: h.Publishes,
		Disconnected: s.refused.has(h.Key), Copies: copies, CreatedAt: kernel.Millis(h.CreatedAt)}
}

// sentView is a sent copy as the apps show it, with latest the original's
// version and seen what its recipient lets the sender know.
func sentView(s *sharingdomain.Sent, host string, latest int, seen sharingdomain.Seen) SentCopy {
	return SentCopy{ID: s.ID, ArtifactID: s.ArtifactID, Title: s.Title, Audience: s.Audience, HostID: s.HostID, Host: host,
		Link: s.Link, To: s.To, Version: s.Version, Behind: s.Behind(latest), Sync: s.Sync, SyncPaused: pausedFor(s), State: s.State(seen), SentBy: s.SentBy, MachineID: s.MachineID,
		CreatedAt: kernel.Millis(s.CreatedAt), UpdatedAt: kernel.Millis(s.UpdatedAt), Name: s.Name, Off: !s.Page.OffAt.IsZero(), EndsAt: endMillis(s.Page)}
}

// pausedFor is whether the owner reads that Keep up to date stopped for s: not
// for a copy by link, where it can't be turned on.
func pausedFor(s *sharingdomain.Sent) bool {
	return s.SyncPaused && !s.Removed() && s.Audience != sharingdomain.AudienceLink
}

// endMillis is the end of a page for the apps, 0 for never.
func endMillis(p sharingdomain.Page) int64 {
	if p.EndsAt.IsZero() {
		return 0
	}
	return kernel.Millis(p.EndsAt)
}

// requestView is an agent's request as the app shows it.
func requestView(r *sharingdomain.PublishRequest, host string) PublishRequestView {
	return PublishRequestView{ID: r.ID, ArtifactID: r.ArtifactID, SessionID: r.SessionID, MachineID: r.MachineID, Agent: r.Agent,
		Dest: r.Dest, HostID: r.HostID, Host: host, To: r.To, Sync: r.Sync, Reason: r.Reason, Status: r.Status, CreatedAt: kernel.Millis(r.CreatedAt)}
}

func hostKeyView(k sharingdomain.HostKey) HostKeyView {
	v := HostKeyView{ID: k.ID, Label: k.Label, CreatedAt: kernel.Millis(k.CreatedAt)}
	if !k.LastUsedAt.IsZero() {
		v.LastUsedAt = kernel.Millis(k.LastUsedAt)
	}
	return v
}

// personView is a profile as others see it on server, flagged when it
// looks like one of the viewer's contacts. Someone with neither a handle nor
// a name (a sender from before handles) is "Someone on <server>": never
// their email address.
func personView(p sharingdomain.Profile, server string, contacts []sharingdomain.Profile) Person {
	name := kernel.CleanName(p.Name)
	if name == "" && p.Handle == "" {
		name = "Someone on " + server
	}
	return Person{ID: string(p.Owner), Handle: p.Handle, Name: name, Server: server, LooksLike: looksLike(p, contacts)}
}

// looksLike is sharingdomain.LooksLike, whatever width or style the letters of a name have.
func looksLike(p sharingdomain.Profile, contacts []sharingdomain.Profile) string {
	p.Name = textform.Plain(p.Name)
	plain := slices.Clone(contacts)
	for i := range plain {
		plain[i].Name = textform.Plain(plain[i].Name)
	}
	return sharingdomain.LooksLike(p, plain)
}
