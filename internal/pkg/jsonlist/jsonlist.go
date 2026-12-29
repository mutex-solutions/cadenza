package jsonlist

import (
	"bytes"
	"encoding/json"
	"errors"
)

// ErrTooLong means a list has more entries than its Max.
var ErrTooLong = errors.New("a list has too many entries")

// Bounded stands for a list in a struct that is decoded only to check it. It
// keeps nothing. A list named more than once is counted each time.
type Bounded struct {
	Max int
	// Each, when set, checks one entry. It must not keep the entry.
	Each func(entry []byte) error
}

// UnmarshalJSON counts the list's entries and stops at the first one too many.
// Anything but a list is left to whoever decodes it for its content.
func (b *Bounded) UnmarshalJSON(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('[') {
		return err
	}
	var entry json.RawMessage
	for n := 0; dec.More(); n++ {
		if n >= b.Max {
			return ErrTooLong
		}
		if err := dec.Decode(&entry); err != nil {
			return err
		}
		if b.Each == nil {
			continue
		}
		if err := b.Each(entry); err != nil {
			return err
		}
	}
	return nil
}
