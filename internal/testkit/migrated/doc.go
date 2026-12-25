// Package migrated gives tests a SQLite database whose schema is already
// there: a test binary runs the migrations once and copies the result into
// each database it opens, instead of running every migration for every test.
// The storage's own tests use it too, so it knows nothing of the store.
package migrated
