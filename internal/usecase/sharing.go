package usecase

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"log/slog"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/links"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// NotifyPorts are what notifications are built from.
type NotifyPorts struct {
	Repo    notifydomain.Repo
	Push    Push
	Library *library.Service
	Sharing *sharing.Service
	// Access tells whether the sign-in a push device came from still holds.
	Access *access.Service
	// Events reads the stored log for catching up after lag.
	Events eventlogdomain.Reader
	Clock  kernel.Clock
	Log    *slog.Logger
}

// NewNotify builds notifications and push.
func NewNotify(p NotifyPorts) *notify.Service {
	return notify.NewService(notify.Deps{Repo: p.Repo, Senders: p.Push.Senders, Describe: Describer(p.Library, p.Sharing), Counter: p.Library,
		Events: p.Events, Clock: p.Clock, Log: p.Log, VAPIDPublicKey: p.Push.VAPIDPublicKey, RelayURL: p.Push.RelayURL,
		RelayServer: p.Push.RelayServer, SignIns: p.Access})
}

// LegalPorts connect reports to live copies and optional email notifications.
type LegalPorts struct {
	Store    legal.Repo
	Sharing  *sharing.Service
	Library  *library.Service
	Accounts *account.Service
	Notify   legal.Notifier
	Clock    kernel.Clock
	Log      *slog.Logger
}

// NewLegal builds reports, takedowns and the terms people accept. A takedown
// tells the account it concerns, and the copies they sent show it.
func NewLegal(ctx context.Context, s Settings, p LegalPorts) (*legal.Service, error) {
	svc, err := legal.NewService(ctx, legal.Deps{Store: p.Store, CheckTarget: p.Sharing.CheckReportTarget, Clock: p.Clock, Log: p.Log,
		Hosts: s.Hosts, TermsVersion: s.TermsVersion, Contact: s.Contact, Notify: p.Notify, TellTakenDown: p.Sharing.TellTakenDown,
		PageOwner: p.Sharing.PageOwner, OtherAdmin: p.Accounts.OtherAdmin, CheckAdmin: p.Accounts.CheckAdmin,
		TellReaders: p.Sharing.TellReaders, TraceTakedown: p.Sharing.TraceTakedown, Public: p.Accounts.Public})
	if err != nil {
		return nil, err
	}
	p.Sharing.UseTakedowns(svc.Down)
	p.Library.UseTakedowns(svc.IsDown)
	return svc, nil
}

// FileSharePorts are what .cadenza files are built from.
type FileSharePorts struct {
	Library  *library.Service
	Files    *files.Service
	Blobs    files.BlobStore
	Settings fileshare.Settings
	Clock    kernel.Clock
	// Key is the server's key; each account signs with one derived from it.
	Key ed25519.PrivateKey
	// Accounts charge opened files against the quota.
	Accounts *account.Service
}

// NewFileShare builds export and opening of .cadenza files.
func NewFileShare(p FileSharePorts) (*fileshare.Service, error) {
	rw, ok := p.Blobs.(fileshare.Blobs)
	if !ok {
		return nil, fmt.Errorf("file storage %T cannot read and write files", p.Blobs)
	}
	return fileshare.NewService(fileshare.Deps{Library: p.Library, Files: p.Files, Blobs: rw, Settings: p.Settings, Clock: p.Clock,
		Key: p.Key, Quota: p.Accounts}), nil
}

// NewLinks reads pasted links on this server's host.
func NewLinks(s Settings, lib *library.Service, sh *sharing.Service) *links.Service {
	return links.NewService([]string{s.PublicHost}, lib, LinkCopies(sh))
}
