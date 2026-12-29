package jsonlist

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckCountsAtAnyDepth(t *testing.T) {
	list := func(entry string, n int) string { return "[" + strings.Repeat(entry+",", n-1) + entry + "]" }
	const data = 256 << 10 // template.MaxDataBytes
	for name, c := range map[string]struct {
		raw  string
		want error
	}{
		"nothing":                        {``, nil},
		"the shortest rows of a chart":   {`{"data":{"values":` + list(`{"x":1}`, data/len(`{"x":1},`)-10) + `}}`, nil},
		"the shortest numbers":           {`{"data":{"values":` + list(`1`, data/2-20) + `}}`, nil},
		"as many objects as fit":         {list(`{}`, MaxHolders-1), nil},
		"one more":                       {list(`{}`, MaxHolders), ErrTooMany},
		"lists in lists":                 {list(list(`[]`, 300), 300), ErrTooMany},
		"many values":                    {list(`0`, MaxValues+1), ErrTooMany},
		"many names":                     {`{` + strings.Repeat(`"a":0,`, MaxValues) + `"a":0}`, ErrTooMany},
		"a list named twice":             {`{"a":` + list(`{}`, MaxHolders/2) + `,"a":` + list(`{}`, MaxHolders/2) + `}`, ErrTooMany},
		"signs in text":                  {`["` + strings.Repeat(`{[,`, MaxValues) + `"]`, nil},
		"signs in text after a quote":    {`["\"` + strings.Repeat(`{[,`, MaxValues) + `"]`, nil},
		"a list after an escaped escape": {`["\\",` + list(`{}`, MaxHolders) + `]`, ErrTooMany},
	} {
		if err := Check([]byte(c.raw)); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}
