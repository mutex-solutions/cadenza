package usecase

import (
	"github.com/google/wire"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// ProviderSet builds every context's service from the ports the
// infrastructure provides.
var ProviderSet = wire.NewSet(
	wire.Struct(new(AccountPorts), "*"), NewAccount,
	NewAccess,
	wire.Struct(new(SigninPorts), "*"), NewSignin,
	files.NewDropper,
	NewFiles, NewCatalog, NewPermission,
	wire.Struct(new(LibraryPorts), "*"), NewLibrary,
	wire.Struct(new(NotifyPorts), "*"), NewNotify,
	wire.Struct(new(LegalPorts), "*"), NewLegal,
	wire.Struct(new(FileSharePorts), "*"), NewFileShare, NewLinks,
	wire.Struct(new(SharingPorts), "*"), NewSharing, NewTakedowns, SharingMailer,
	wire.Bind(new(account.Remover), new(*sharing.Takedowns)),
)
