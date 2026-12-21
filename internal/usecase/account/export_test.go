package account

import (
	"context"
	"time"
)

// SetImportCheckTime replaces how long an import's checks may take.
func SetImportCheckTime(s *Service, d time.Duration) { s.importCheckTime = d }

// RenderImported renders tables as an import does.
func RenderImported(ctx context.Context, s *Service, tables []Table) error {
	return s.renderImported(ctx, tables)
}
