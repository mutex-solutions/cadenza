package usecase

import (
	"log/slog"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// NewFiles builds the files context, held to each account's quota.
func NewFiles(repo files.Repo, blobs files.BlobStore, clock kernel.Clock, accounts *account.Service, dropper *files.Dropper) *files.Service {
	svc := files.NewService(repo, blobs, clock)
	svc.UseDropper(dropper)
	svc.UseQuota(accounts)
	return svc
}

// NewCatalog builds the template catalog, held to each account's quota.
func NewCatalog(repo catalogdomain.Repo, render template.Renderer, clock kernel.Clock, accounts *account.Service) *catalog.Service {
	svc := catalog.NewService(repo, render, clock)
	svc.UseQuota(accounts)
	return svc
}

// NewPermission builds the permission context; it reads artifacts through
// the library's store and sessions through the access context.
func NewPermission(st permission.Store, lib library.Store, sessions *access.Service, clock kernel.Clock, bus *eventlog.Bus) *permission.Service {
	return permission.NewService(permission.Deps{Store: st, Artifacts: library.Artifacts{Store: lib}, Sessions: sessions, Clock: clock, Publisher: bus})
}

// LibraryPorts are what the library context is built from: its store and
// the other contexts it calls.
type LibraryPorts struct {
	Store       library.Store
	Files       *files.Service
	Templates   *catalog.Service
	Renderer    library.Renderer
	Clock       kernel.Clock
	Bus         *eventlog.Bus
	Permissions *permission.Service
	Sessions    *access.Service
	Accounts    *account.Service
	Log         *slog.Logger
}

// NewLibrary builds the library context.
func NewLibrary(s Settings, p LibraryPorts) *library.Service {
	return library.NewService(library.Deps{Store: p.Store, Files: p.Files, Templates: p.Templates, Renderer: p.Renderer,
		Clock: p.Clock, Publisher: p.Bus, Permissions: p.Permissions, Sessions: p.Sessions, Quota: p.Accounts, NewNotes: p.Accounts,
		BaseURL: s.WebURL, PublicURL: s.PublicURL, Log: p.Log})
}
