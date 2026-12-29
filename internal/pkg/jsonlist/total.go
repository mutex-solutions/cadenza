package jsonlist

import "errors"

// MaxHolders and MaxValues are how many lists and objects, and how many values
// of any kind, Check lets one JSON text have. The most data a template takes
// (template.MaxDataBytes) fits, however short its rows are.
const (
	MaxHolders = 1 << 16
	MaxValues  = 1 << 18
)

// ErrTooMany means a JSON text has more lists, objects or values than Check
// lets it have.
var ErrTooMany = errors.New("too many lists, objects or values")

// Check counts what a JSON text decodes to, at any depth, without decoding it.
// An empty object of two bytes becomes one of a hundred. Text that is not
// valid JSON is left to whoever decodes it.
func Check(raw []byte) error {
	holders, values, quoted := 0, 0, false
	for i := 0; i < len(raw); i++ {
		switch c := raw[i]; {
		case quoted && c == '\\':
			i++
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '{' || c == '[':
			holders++
			values++
		case c == ',':
			values++
		}
		if holders > MaxHolders || values > MaxValues {
			return ErrTooMany
		}
	}
	return nil
}
