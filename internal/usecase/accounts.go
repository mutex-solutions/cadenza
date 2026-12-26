package usecase

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// AccountPorts are what the account context is built from.
type AccountPorts struct {
	Bus      *eventlog.Bus
	Store    account.Store
	Settings account.Settings
	Mailer   account.Mailer
	Archive  account.Archive
	Blobs    files.BlobStore
	// Sweeper removes import blobs no owner holds any more, under the
	// locks uploads use.
	Sweeper *files.Dropper
	// Remover takes down reported copies (the sharing context).
	Remover account.Remover
	// Renderer rebuilds stored HTML from Markdown on import.
	Renderer account.Renderer
	// Updates sends the daily update check; nil in a build without a key.
	Updates account.Updates
	// Place names the open database for the update check.
	Place account.Place
	Clock kernel.Clock
	Log   *slog.Logger
}

// NewAccount builds the account context and loads the mode, email and
// limits.
func NewAccount(ctx context.Context, s Settings, p AccountPorts) (*account.Service, error) {
	bytes, _ := p.Blobs.(account.Blobs) // disk and S3 storage both read and write bytes
	svc := account.NewService(account.Deps{Store: p.Store, Settings: p.Settings, Mailer: p.Mailer, Archive: p.Archive,
		Blobs: bytes, Sweeper: p.Sweeper, Remover: p.Remover, Renderer: p.Renderer, Updates: p.Updates, Place: p.Place,
		Bus: p.Bus, Clock: p.Clock, Config: s.Account, Log: p.Log})
	if err := svc.Load(ctx); err != nil {
		return nil, fmt.Errorf("accounts: %w", err)
	}
	p.Log.Info("server mode", "mode", svc.Mode(), "locked", s.Account.ModeEnv != "", "email", p.Mailer != nil)
	return svc, nil
}
