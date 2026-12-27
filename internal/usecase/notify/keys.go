package notify

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// KeyRequested tells the phones of those who allowed a computer that request
// id for a key waits, and how many it told. signIns are the sign-ins that
// allowed it (accessdomain's Principal.SignIn). A phone hears of it only if
// its app shows such requests and is still signed in as one of them.
//
// It takes no text, so nothing an agent wrote can be in it. During quiet hours
// it tells nobody and keeps nothing for later: the request is over by then.
func (s *Service) KeyRequested(ctx context.Context, owner kernel.OwnerID, id string, signIns []string) (sent int, err error) {
	set, err := s.settings(ctx, owner)
	if err != nil || set.QuietAt(s.clock.Now()) {
		return 0, err
	}
	devices, err := s.repo.ListActiveDevices(ctx, owner)
	if err != nil {
		return 0, err
	}
	devices = slices.DeleteFunc(devices, func(d notifydomain.Device) bool { return !showsKeysFor(&d, signIns) })
	out, err := s.sendTo(ctx, owner, devices, Message{Kind: notifydomain.KindKey, Title: "An agent asks for a key", Body: bodyOpenRequest,
		ThreadID: id, Data: map[string]string{"kind": notifydomain.KindKey, "id": id}, allowed: signIns})
	return out.sent, err
}

// showsKeysFor says whether a device may hear of a request. A browser never
// does, whatever it says of itself: there the request waits in the settings.
func showsKeysFor(d *notifydomain.Device, signIns []string) bool {
	return d.DisabledAt == nil && d.Keys && d.Provider != ProviderWebPush && d.SignIn != "" && slices.Contains(signIns, d.SignIn)
}
