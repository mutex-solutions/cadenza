package usecase

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"log/slog"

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

// NewNotify builds notifications and push.
func NewNotify(repo notifydomain.Repo, push Push, lib *library.Service, sh *sharing.Service, signIns *access.Service, clock kernel.Clock,
	log *slog.Logger) *notify.Service {
	return notify.NewService(notify.Deps{Repo: repo, Senders: push.Senders, Describe: Describer(lib, sh), Counter: lib, Clock: clock, Log: log,
		VAPIDPublicKey: push.VAPIDPublicKey, RelayURL: push.RelayURL, RelayServer: push.RelayServer, SignIns: signIns})
}

// NewLegal builds reports, takedowns and the terms people accept.
func NewLegal(ctx context.Context, s Settings, repo legal.Repo, clock kernel.Clock, log *slog.Logger) (*legal.Service, error) {
	return legal.NewService(ctx, legal.Deps{Store: repo, Clock: clock, Log: log, Hosts: s.Hosts, TermsVersion: s.TermsVersion})
}

// NewFileShare builds export and opening of .cadenza files, signed with key.
func NewFileShare(lib *library.Service, fs *files.Service, blobs files.BlobStore, settings fileshare.Settings,
	clock kernel.Clock, key ed25519.PrivateKey, accounts *account.Service) (*fileshare.Service, error) {
	rw, ok := blobs.(fileshare.Blobs)
	if !ok {
		return nil, fmt.Errorf("file storage %T cannot read and write files", blobs)
	}
	return fileshare.NewService(fileshare.Deps{Library: lib, Files: fs, Blobs: rw, Settings: settings, Clock: clock, Key: key,
		Quota: accounts}), nil
}

// NewLinks reads pasted links on this server's host.
func NewLinks(s Settings, lib *library.Service, sh *sharing.Service) *links.Service {
	return links.NewService([]string{s.PublicHost}, lib, LinkCopies(sh))
}
