// A held call keeps its request id until it ends, so an id has a size limit.

package mcphttp

import (
	"bytes"
	"encoding/json"
)

// maxID is the longest request id taken, in bytes as sent. Clients count, or
// send a UUID.
const maxID = 1 << 10

// sentID notes whether any id read into it was too long: a message can name
// its id twice, and readers differ in which one counts.
type sentID struct{ long bool }

func (id *sentID) UnmarshalJSON(raw []byte) error {
	id.long = id.long || len(raw) > maxID
	return nil
}

// sentIDs are the ids of one message: its own, and the one it cancels.
type sentIDs struct {
	ID     sentID `json:"id"`
	Params struct {
		RequestID sentID `json:"requestId"`
	} `json:"params"`
}

// longID reports whether a message, or one of a batch, has an id over maxID.
func longID(raw []byte) bool {
	messages := make([]sentIDs, 1)
	raw = bytes.TrimSpace(raw)
	// The library reads the first value and nothing after it, so this does
	// too. An error is the library's to answer; the ids are read all the same.
	first := json.NewDecoder(bytes.NewReader(raw))
	if len(raw) > 0 && raw[0] == '[' {
		_ = first.Decode(&messages)
	} else {
		_ = first.Decode(&messages[0])
	}
	for _, m := range messages {
		if m.ID.long || m.Params.RequestID.long {
			return true
		}
	}
	return false
}
