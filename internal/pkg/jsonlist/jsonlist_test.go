package jsonlist

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestBounded(t *testing.T) {
	inner := func(entry []byte) error {
		in := struct{ B Bounded }{Bounded{Max: 1}}
		return json.Unmarshal(entry, &in)
	}
	for raw, want := range map[string]error{
		`{}`: nil, `{"A":null}`: nil, `{"A":[]}`: nil, `{"A":[1,{"x":[1,2,3]}]}`: nil, `{"A":"text"}`: nil,
		`{"A":[1,2,3]}`:             ErrTooLong,
		`{"a":[1,2,3]}`:             ErrTooLong,
		`{"A":[1,2,3],"A":[]}`:      ErrTooLong,
		`{"A":[],"A":[1,2,3]}`:      ErrTooLong,
		`{"A":[{"B":[1]},{}]}`:      nil,
		`{"A":[{},{"B":[1,2]}]}`:    ErrTooLong,
		`{"A":[{"B":[1,2],"B":0}]}`: ErrTooLong,
	} {
		in := struct{ A Bounded }{Bounded{Max: 2, Each: func(e []byte) error {
			if e[0] != '{' {
				return nil
			}
			return inner(e)
		}}}
		if err := json.Unmarshal([]byte(raw), &in); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", raw, err, want)
		}
	}
}
