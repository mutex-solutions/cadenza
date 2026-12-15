package infrastructure

import (
	"github.com/google/wire"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/markdown"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// ProviderSet builds storage, file storage, push, email, sign-in providers
// and Markdown, and binds them to the ports the use cases declare.
var ProviderSet = wire.NewSet(
	OpenDatabase,
	AccessStore, AccountStore, AccountArchive, LibraryStore, PermissionStore, FilesRepo, CatalogRepo, NotifyRepo,
	EventReader, LegalRepo, SettingsStore, AccountSettings, FileShareSettings,
	NewBus,
	Clock,
	NewBlobs, BlobStore,
	NewPush,
	NewMailer,
	NewSSO, NewPasskeys,
	FileSigningKey,
	markdown.New,
	wire.Bind(new(template.Renderer), new(*markdown.Renderer)),
	wire.Bind(new(library.Renderer), new(*markdown.Renderer)),
)
