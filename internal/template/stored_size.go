package template

import (
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// MarshalStored is v as JSON for a definition to store. Signs such as < stay
// as they are: written as \u003c they make it six times as long, and what is
// stored is read under the limit for what is sent.
func MarshalStored(v any) (json.RawMessage, error) { return encode(v) }

// CheckStoredSize refuses a definition nobody could open again.
func CheckStoredSize(raw json.RawMessage) error {
	c := &checker{}
	if len(raw) > MaxDataBytes {
		c.add("the template "+media.Over(int64(len(raw)), MaxDataBytes)+" with its labels filled in", "shorten the guide and the example")
	}
	return c.err("template definition")
}
