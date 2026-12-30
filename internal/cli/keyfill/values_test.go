package keyfill

import (
	"bufio"
	"encoding/json"
	"net"
	"slices"
	"strings"
	"testing"
	"time"
)

// deafBrowser keeps hold of what is written to it, and answers nothing.
type deafBrowser struct {
	net.Conn
	parts [][]byte
}

func (c *deafBrowser) SetDeadline(time.Time) error { return nil }

func (c *deafBrowser) Write(b []byte) (int, error) {
	c.parts = append(c.parts, b)
	return len(b), nil
}

// The message with the values is overwritten also where no answer comes.
func TestTheMessageWithTheValuesIsOverwritten(t *testing.T) {
	c := &deafBrowser{}
	s := &socket{Conn: c, r: bufio.NewReader(strings.NewReader(""))}
	if err := s.callWith("fill", object{"value": nil}, [][]byte{[]byte("marker")}, nil); err == nil {
		t.Fatal("an answer came")
	}
	message := c.parts[len(c.parts)-1]
	if len(message) < len("marker") || slices.ContainsFunc(message, func(b byte) bool { return b != 0 }) {
		t.Errorf("%d bytes are left as they were sent", len(message))
	}
}

func TestValuesStandInTheMessageAsJSONHasThem(t *testing.T) {
	values := []string{`plain`, `"quoted" \ and 雪🔑`, "a\tb", `{"value":null}`, "<&>"}
	raw := make([][]byte, len(values))
	for i, v := range values {
		raw[i] = []byte(v)
	}
	message, err := json.Marshal(object{"id": 7, "params": object{"arguments": []object{{"value": `{"value":null}`}, {"value": nil}}, "z": "end"}})
	if err != nil {
		t.Fatal(err)
	}
	got := withValues(message, raw)
	var read struct {
		ID     int
		Params struct {
			Arguments []struct{ Value any }
			Z         string
		}
	}
	if err := json.Unmarshal(got, &read); err != nil {
		t.Fatalf("%v: %s", err, got)
	}
	var back []string
	for _, v := range read.Params.Arguments[1].Value.([]any) {
		back = append(back, v.(string))
	}
	if !slices.Equal(back, values) || read.ID != 7 || read.Params.Z != "end" || read.Params.Arguments[0].Value != `{"value":null}` {
		t.Errorf("%s", got)
	}
	// Even where every letter has to be spelled out, the first room is enough.
	worst := [][]byte{make([]byte, 4096), make([]byte, 4096)}
	if b := withValues([]byte(`{"value":null}`), worst); cap(b) != len(`{"value":null}`)*2+2*(6*4096+3) {
		t.Errorf("it grew to %d", cap(b))
	}
}
