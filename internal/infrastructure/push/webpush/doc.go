// Package webpush sends notifications to browsers with the Web Push
// protocol, signed with the server's VAPID key. It implements notify.Sender
// for the "webpush" provider, and for "unifiedpush": UnifiedPush
// distributors (ntfy and others) take the same encrypted Web Push messages,
// so Android phones without Google services need no relay (ADR-0016).
package webpush
