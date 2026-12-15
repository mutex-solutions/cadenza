// Package sharing is copies and where they go (ADR-0005, ADR-0012,
// ADR-0022): share hosts and the public copies sent to them, copies sent to
// people with their consent (requests, contacts, blocks, reports, invites),
// and agents' publish and send requests. A copy freezes one version and
// records its origin; the original and the copy never change or delete
// each other. On a host, keys let other servers publish and manage only
// the copies they made. The rules with no I/O are in
// internal/domain/sharingdomain.
package sharing
