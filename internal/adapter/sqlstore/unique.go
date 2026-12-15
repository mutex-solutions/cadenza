package sqlstore

import "errors"

// Codes that mean an insert broke a unique index or key.
const (
	pgUniqueViolation     = "23505" // Postgres SQLSTATE unique_violation
	sqliteConstraintUniq  = 2067    // SQLITE_CONSTRAINT_UNIQUE
	sqliteConstraintPrimK = 1555    // SQLITE_CONSTRAINT_PRIMARYKEY
)

// IsUniqueViolation reports whether err is an insert that broke a unique
// index or key, on either engine. It looks at the drivers' error codes
// through their methods, so this package needs neither driver.
func IsUniqueViolation(err error) bool {
	var pg interface{ SQLState() string }
	if errors.As(err, &pg) {
		return pg.SQLState() == pgUniqueViolation
	}
	var lite interface{ Code() int }
	if errors.As(err, &lite) {
		return lite.Code() == sqliteConstraintUniq || lite.Code() == sqliteConstraintPrimK
	}
	return false
}
