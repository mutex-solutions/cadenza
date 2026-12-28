package usecase

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Describer explains events for notifications: a copy shared with the
// owner or taken down is the sharing context's to describe, everything else
// the library's.
func Describer(lib *library.Service, sh *sharing.Service) notify.Describer {
	return eventDescriber{lib: lib, sh: sh}
}

type eventDescriber struct {
	lib *library.Service
	sh  *sharing.Service
}

// Describe looks up what an event is about.
func (d eventDescriber) Describe(ctx context.Context, e eventlogdomain.Event) (library.EventInfo, error) {
	switch e.Kind {
	case eventlogdomain.EventCopyShared:
		return d.sh.DescribeShared(ctx, e.Owner, e.RefID)
	case eventlogdomain.EventPublishRequested:
		session, err := d.sh.PublishRequester(ctx, e.Owner, e.RefID)
		if err != nil {
			return library.EventInfo{}, err
		}
		e.SessionID = session
	case eventlogdomain.EventCopyTakenDown:
		return d.sh.DescribeTakenDown(ctx, e.Owner, e.RefID)
	case eventlogdomain.EventCopyPublished:
		return d.published(ctx, e)
	case eventlogdomain.EventSharingChanged:
		if m, ok, err := d.sh.MentionNotice(ctx, e.Owner, e.ThreadID, e.RefID); ok {
			if err != nil {
				return library.EventInfo{}, err
			}
			return d.mention(ctx, e, m)
		}
		return d.cameIn(ctx, e)
	}
	info, err := d.lib.Describe(ctx, e)
	if err != nil {
		return info, err
	}
	if info.Owner == "" {
		if info.Person != "" {
			info.Machine = ""
			info.Agent, err = d.sh.NameOf(ctx, e.Owner, info.Person)
		}
		return info, err
	}
	if e.Kind == eventlogdomain.EventSharedChanged {
		if e.RefID == library.MentionRef {
			info.Mention = library.MentionRef
			return info, nil
		}
		// It also says that a role changed; only what is new notifies.
		if _, _, err := d.sh.CameIn(ctx, info.Owner, e.ThreadID, e.Owner, e.At); err != nil {
			return library.EventInfo{}, err
		}
	}
	info.SharedBy, err = d.sh.NameOf(ctx, e.Owner, info.Owner)
	return info, err
}

func (d eventDescriber) mention(ctx context.Context, e eventlogdomain.Event, m sharing.Mention) (library.EventInfo, error) {
	info, err := d.lib.Describe(ctx, e)
	if err != nil {
		return info, err
	}
	info.Mention, info.Handle, info.Machine = m.State, m.Handle, ""
	if m.By.Kind == librarydomain.ActorAgent {
		info.Agent, err = d.lib.MentionAgent(ctx, m.Owner, m.By.ID)
	} else {
		info.Agent, err = d.sh.NameOf(ctx, e.Owner, kernel.OwnerID(m.By.ID))
	}
	return info, err
}

// cameIn names the person who can open the owner's artifact since the event.
func (d eventDescriber) cameIn(ctx context.Context, e eventlogdomain.Event) (library.EventInfo, error) {
	who, byLink, err := d.sh.CameIn(ctx, e.Owner, e.ThreadID, kernel.OwnerID(e.RefID), e.At)
	if err != nil {
		return library.EventInfo{}, err
	}
	info, err := d.lib.Describe(ctx, e)
	info.Agent, info.Machine, info.ByLink = who, "", byLink
	return info, err
}

// Opens reports whether the account can open the artifact now.
func (d eventDescriber) Opens(ctx context.Context, account kernel.OwnerID, artifactID string) (bool, error) {
	return d.lib.Opens(ctx, account, artifactID)
}

// published names the agent that made the link, which may not be the one that
// made the artifact.
func (d eventDescriber) published(ctx context.Context, e eventlogdomain.Event) (library.EventInfo, error) {
	info, err := d.lib.Describe(ctx, e)
	if err != nil {
		return info, err
	}
	link, err := d.sh.PublishedBy(ctx, e.Owner, e.RefID)
	if err != nil {
		return info, err
	}
	info.Agent, info.Synced = library.AgentWho(link.Agent), link.Sync
	info.Machine, err = d.lib.MachineName(ctx, e.Owner, link.MachineID)
	return info, err
}
