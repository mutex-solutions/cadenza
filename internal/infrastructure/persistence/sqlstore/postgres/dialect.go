package postgres

import "github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"

// dialect tells the shared query builders which engine this is.
const dialect = sqlstore.Postgres

// fillHold is 0: reading older artifacts for search locks one at a time, so
// that only a change to that same artifact waits.
const fillHold = 0
