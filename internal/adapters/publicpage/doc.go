// Package publicpage serves the pages people without the app read: a
// public copy at /p/<slug>, a copy sent to a person at /s/<slug> (signed in,
// R38), and the share invite links (R40, R73). Pages work without
// JavaScript, carry a strict content policy with no scripts at all, and ask
// not to be indexed (threat model T9).
package publicpage
