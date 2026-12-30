package infrastructure

import (
	"github.com/google/wire"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/markdown"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// ProviderSet builds storage, file storage, push, email, sign-in providers
// and Markdown, and binds them to the ports the use cases declare.
var ProviderSet = wire.NewSet(
	OpenDatabase,
	AccessStore, AccountStore, AccountArchive, LibraryStore, PermissionStore, FilesRepo, CatalogRepo, NotifyRepo,
	EventReader, LegalRepo, SharingStore, SettingsStore, AccountSettings, DatabasePlace, FileShareSettings,
	NewBus,
	Clock,
	NewBlobs, BlobStore,
	NewPush,
	NewMailer, ReportNotifier,
	NewSSO, NewPasskeys, NewHumanCheck,
	FileSigningKey, AddressSealer, ServerID,
	markdown.New,
	wire.Bind(new(template.Renderer), new(*markdown.Renderer)),
	wire.Bind(new(library.Renderer), new(*markdown.Renderer)),
	wire.Bind(new(sharing.Renderer), new(*markdown.Renderer)),
	wire.Bind(new(account.Renderer), new(*markdown.Renderer)),
	NewHostClient,
	NewDiscovery,
	NewUpdates,
)
