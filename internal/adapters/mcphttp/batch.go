// Older clients can batch messages. Count just the top level, stopping at
// the limit instead of allocating an entry for every message.

package mcphttp

import (
	"bytes"
	"encoding/json"
)

const maxBatch = 20

func batchFits(raw []byte) bool {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '[' {
		return true
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if _, err := d.Token(); err != nil {
		return false
	}
	var msg json.RawMessage
	for n := 0; d.More(); n++ {
		if n >= maxBatch || d.Decode(&msg) != nil {
			return false
		}
	}
	return true
}
