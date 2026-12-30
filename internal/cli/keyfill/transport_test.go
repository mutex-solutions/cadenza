package keyfill

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"testing"
)

func frame(text []byte) []byte {
	return append(binary.BigEndian.AppendUint64([]byte{129, 127}, uint64(len(text))), text...)
}

// While somebody listens the browser may say more than is read, and the answer
// after it still arrives.
func TestALongEventIsSkipped(t *testing.T) {
	said := append(frame(bytes.Repeat([]byte{'x'}, maxMessage+1)), frame([]byte(`{"id":1}`))...)
	s := socket{r: bufio.NewReader(bytes.NewReader(said))}
	if _, err := s.receive(); err == nil {
		t.Error("a long answer was taken")
	}
	s = socket{r: bufio.NewReader(bytes.NewReader(said)), event: func(string, json.RawMessage) {}}
	first, err := s.receive()
	second, err2 := s.receive()
	if err != nil || err2 != nil || string(first) != "{}" || string(second) != `{"id":1}` {
		t.Errorf("%q %v, %q %v", first, err, second, err2)
	}
}

// watched keeps every larger piece of memory that is read into.
type watched struct {
	from io.Reader
	into [][]byte
}

func (r *watched) Read(p []byte) (int, error) {
	n, err := r.from.Read(p)
	if len(p) > 16 {
		r.into = append(r.into, p[:n])
	}
	return n, err
}

// Whatever becomes of a message, nothing of it stays in memory: one that is
// skipped in the middle, and one that breaks off.
func TestAMessageThatIsNotTakenIsWiped(t *testing.T) {
	secret := bytes.Repeat([]byte("made-up "), 100)
	more := func(text []byte) []byte {
		return append(binary.BigEndian.AppendUint64([]byte{1, 127}, uint64(len(text))), text...)
	}
	last := func(text []byte) []byte {
		return append(binary.BigEndian.AppendUint64([]byte{128, 127}, uint64(len(text))), text...)
	}
	long := bytes.Repeat([]byte("made-up "), maxMessage/8+1)
	for name, c := range map[string]struct {
		said []byte
		ok   bool
	}{
		"skipped at once":        {frame(long), true},
		"skipped in the middle":  {append(more(secret), last(long)...), true},
		"breaks off":             {append(more(secret), last(secret)[:60]...), false},
		"another kind of frame":  {append(more(secret), frame(secret)...), false},
		"breaks off in the skip": {frame(long)[:maxMessage], false},
	} {
		r := &watched{from: bytes.NewReader(c.said)}
		s := socket{r: bufio.NewReaderSize(r, 16), event: func(string, json.RawMessage) {}}
		if _, err := s.receive(); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
		if len(r.into) == 0 {
			t.Errorf("%s: nothing was read", name)
		}
		for _, p := range r.into {
			if len(bytes.Trim(p, "\x00")) != 0 {
				t.Errorf("%s: %d bytes stay", name, len(p))
				break
			}
		}
	}
}

// What the browser says of a form it sends has the filled values.
func TestAnEventIsWipedOnceItIsHeard(t *testing.T) {
	ours, browser := net.Pipe()
	defer ours.Close()
	defer browser.Close()
	go func() {
		_, _ = browser.Read(make([]byte, 4096)) // the header, then the call
		_, _ = browser.Read(make([]byte, 4096))
		_, _ = browser.Write(append(frame([]byte(`{"method":"M","params":{"postData":"made-up"}}`)), frame([]byte(`{"id":1,"result":{}}`))...))
	}()
	var kept json.RawMessage
	heard := ""
	s := socket{Conn: ours, r: bufio.NewReader(ours), event: func(method string, params json.RawMessage) { kept, heard = params, method+string(params) }}
	if err := s.call("N", object{}, &struct{}{}); err != nil {
		t.Fatal(err)
	}
	if heard != `M{"postData":"made-up"}` || len(bytes.Trim(kept, "\x00")) != 0 {
		t.Errorf("heard %q, kept %q", heard, kept)
	}
}

func TestOnlyAFormToTheSiteIsSeen(t *testing.T) {
	for said, want := range map[string]sending{
		`{"frameId":"F","type":"Document","request":{"method":"POST","url":"https://studio.test/ok"}}`:     {any: true, seen: true},
		`{"frameId":"F","type":"Document","request":{"method":"GET","url":"https://studio.test/ok"}}`:      {any: true},
		`{"frameId":"F","type":"Document","request":{"method":"POST","url":"https://other.test/ok"}}`:      {any: true},
		`{"frameId":"F","type":"Document","request":{"method":"POST","url":"https://studio.test:81/ok"}}`:  {any: true},
		`{"frameId":"F","type":"Document","request":{"method":"POST","url":"https://a:b@studio.test/ok"}}`: {any: true},
		`{"frameId":"G","type":"Document","request":{"method":"POST","url":"https://studio.test/ok"}}`:     {},
		`{"frameId":"F","type":"Fetch","request":{"method":"POST","url":"https://studio.test/ok"}}`:        {},
	} {
		s := sending{site: "https://studio.test", frame: "F"}
		s.hear("Network.requestWillBeSent", json.RawMessage(said))
		if s.any != want.any || s.seen != want.seen {
			t.Errorf("%s: %+v", said, s)
		}
		s.hear("Network.requestWillBeSent", json.RawMessage(`{"frameId":"F","type":"Document","request":{"method":"POST","url":"https://studio.test/ok"}}`))
		if want.any && s.seen != want.seen {
			t.Error("a later one changed what was seen")
		}
	}
}
