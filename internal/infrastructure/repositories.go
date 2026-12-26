package infrastructure

import (
	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// AccessStore is the access context's repository.
func AccessStore(d *Database) access.Store { return d.Store.Access() }

// AccountStore is the account context's repository.
func AccountStore(d *Database) account.Store { return d.Store.Account() }

// AccountArchive exports and imports one account's rows.
func AccountArchive(d *Database) account.Archive { return d.Store.Archive() }

// LibraryStore is the library context's repository.
func LibraryStore(d *Database) library.Store { return d.Store.Library() }

// PermissionStore is the permission context's repository.
func PermissionStore(d *Database) permission.Store { return d.Store.Permission() }

// FilesRepo is the files context's repository.
func FilesRepo(d *Database) files.Repo { return d.Store.Files() }

// CatalogRepo is the template catalog's repository.
func CatalogRepo(d *Database) catalogdomain.Repo { return d.Store.Catalog() }

// NotifyRepo is the notify context's repository.
func NotifyRepo(d *Database) notifydomain.Repo { return d.Store.Notify() }

// EventReader reads the numbered change log.
func EventReader(d *Database) eventlogdomain.Reader { return d.Store.Events() }

// LegalRepo is the legal context's repository.
func LegalRepo(d *Database) legal.Repo { return d.Store.Legal() }

// SharingStore is the sharing context's store.
func SharingStore(d *Database) sharing.Store { return d.Store.Sharing() }

// SettingsStore keeps the server's own settings and secrets.
func SettingsStore(d *Database) sqlstore.Settings { return d.Store.Settings() }

// AccountSettings are the settings the account context keeps (the mode).
func AccountSettings(st sqlstore.Settings) account.Settings { return st }

// DatabasePlace names the open database for the update check.
func DatabasePlace(d *Database) account.Place { return d.Store.Place }

// FileShareSettings are the settings the file sharing context keeps.
func FileShareSettings(st sqlstore.Settings) fileshare.Settings { return st }
