//go:build wireinject

package app

import (
	"context"
	"log/slog"

	"github.com/google/wire"

	"github.com/mutex-solutions/cadenza/internal/adapters"
	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/infrastructure"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/turnstile"
	"github.com/mutex-solutions/cadenza/internal/usecase"
)

// initialize builds the whole server from its configuration. `make gen`
// writes the body into wire_gen.go.
func initialize(ctx context.Context, cfg Config, version Version, log *slog.Logger, wrap sqlstore.DriverWrapper) (*Server, func(), error) {
	wire.Build(infrastructure.ProviderSet, usecase.ProviderSet, adapters.ProviderSet, ProviderSet,
		wire.Bind(new(httpapi.HumanCheck), new(*turnstile.Verifier)))
	return nil, nil, nil
}
