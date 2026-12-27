package control

import "errors"

// From macOS's sys/ucred.h.
const (
	xucredVersion   = 0
	xucredMaxGroups = 16
)

// userOfXucred is the user in a Mac's answer to who opened a connection. An
// answer that was not filled in would say root: it has no group. This file is
// for every system so that its test is too.
func userOfXucred(version, user uint32, groups int16) (uint32, error) {
	if version != xucredVersion || groups < 1 || groups > xucredMaxGroups {
		return 0, errors.New("who opened the connection: not an answer this program knows")
	}
	return user, nil
}
