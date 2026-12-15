// Package notify decides when the owner is told something (plan D14,
// ADR-0016): which kinds notify, private titles, quiet hours with one
// summary at their end, and one notification per event. It sends through
// every registered device's provider with the badge count, and logs each send.
package notify
