package usecase

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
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
	}
	return d.lib.Describe(ctx, e)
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
	info.Agent, info.Synced = link.Agent, link.Sync
	info.Machine, err = d.lib.MachineName(ctx, e.Owner, link.MachineID)
	return info, err
}
