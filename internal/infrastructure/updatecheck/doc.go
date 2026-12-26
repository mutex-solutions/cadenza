// Package updatecheck asks the project's update service which Cadenza
// version is the newest (docs/update-check.md). The request carries a random
// id of the server, so that the project can count installations; it carries
// nothing about the server or its people. When to ask, and whether at all, is
// the account context's (internal/usecase/account/updatecheck.go).
package updatecheck
