package sqlite

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// dialect tells the shared query builders which engine this is.
const dialect = sqlstore.SQLite

// fillHold is how long reading older artifacts for search keeps the one
// writer before it lets others write.
const fillHold = 5 * time.Millisecond
