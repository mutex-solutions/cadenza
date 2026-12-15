package usecase

import "github.com/google/wire"

// ProviderSet builds every context's service from the ports the
// infrastructure provides.
var ProviderSet = wire.NewSet(
	wire.Struct(new(AccountPorts), "*"), NewAccount,
	NewAccess,
	wire.Struct(new(SigninPorts), "*"), NewSignin,
	NewFiles, NewCatalog, NewPermission,
	wire.Struct(new(LibraryPorts), "*"), NewLibrary,
	NewNotify, NewLegal, NewFileShare, NewLinks,
)
