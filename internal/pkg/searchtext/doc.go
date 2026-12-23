// Package searchtext splits text into the words library search indexes and
// looks for. The index, the queries and the names matched in Go all use it,
// so what is found never depends on the database engine or its locale.
//
// The words are stored: a change to what this package returns needs a
// migration that makes them again. The apps search what they keep offline by
// the same rules, in client/packages/app-state/src/library/searchWords.ts.
package searchtext
