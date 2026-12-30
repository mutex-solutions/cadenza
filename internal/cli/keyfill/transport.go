package keyfill

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6455 requires SHA-1 for the upgrade handshake
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

var errPage = errors.New("browser connection lost")

const (
	maxMessage = 1 << 20
	maxSkipped = 1 << 28
)

// Only a local DevTools page endpoint. Neither proxies nor redirects are
// involved. A browser Origin header would require relaxing Chromium's policy.
type socket struct {
	net.Conn
	r   *bufio.Reader
	seq int
	// event hears what the browser says between its answers, if anybody listens.
	event func(method string, params json.RawMessage)
}

func connect(addr, id string) (*socket, error) {
	c, e := net.DialTimeout("tcp", addr, 3*time.Second)
	if e != nil {
		return nil, errPage
	}
	// A small buffer keeps nothing of a message: it is read straight to where it
	// is wiped.
	s := &socket{Conn: c, r: bufio.NewReaderSize(c, 16)}
	if !s.upgrade(addr, id) {
		_ = c.Close()
		return nil, errPage
	}
	return s, nil
}

func (s *socket) upgrade(addr, id string) bool {
	if s.SetDeadline(time.Now().Add(3*time.Second)) != nil {
		return false
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	k := base64.StdEncoding.EncodeToString(nonce[:])
	// SHA-1 here is the mandatory RFC 6455 handshake constant, not authentication.
	sum := sha1.Sum([]byte(k + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11")) //nolint:gosec // required by RFC 6455, not password hashing
	_, err := fmt.Fprintf(s, "GET /devtools/page/%s HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n", id, addr, k)
	if err != nil {
		return false
	}
	resp, err := http.ReadResponse(s.r, nil)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 101 && resp.Header.Get("Sec-WebSocket-Accept") == base64.StdEncoding.EncodeToString(sum[:])
}

// DevTools sends uncompressed text. Refuse extensions, control frames and
// oversized replies rather than attempting to recover a lost acknowledgment.
func (s *socket) receive() ([]byte, error) {
	var data []byte
	op, skip := byte(1), false
	fail := func() ([]byte, error) { clear(data); return nil, errPage }
	for {
		var h [2]byte
		if _, err := io.ReadFull(s.r, h[:]); err != nil || h[0]&127 != op || h[1] >= 128 {
			return fail()
		}
		op = 0
		n, err := s.frameSize(h[1])
		if err != nil {
			return fail()
		}
		if skip || n > maxMessage || len(data)+int(n) > maxMessage {
			skip = true
			clear(data)
			// Only what the browser says by itself is that long, not an answer.
			if s.event == nil || n > maxSkipped || !s.discard(int64(n)) {
				return nil, errPage
			}
			if h[0] >= 128 {
				return []byte("{}"), nil
			}
			continue
		}
		at := len(data)
		longer := append(make([]byte, 0, at+int(n)), data...)
		clear(data)
		data = longer[:at+int(n)]
		if _, err := io.ReadFull(s.r, data[at:]); err != nil {
			return fail()
		}
		if h[0] >= 128 {
			return data, nil
		}
	}
}

// discard reads over n bytes. They may have a value in them: io.Discard would
// leave its last part in a buffer that others get.
func (s *socket) discard(n int64) bool {
	buf := make([]byte, 16<<10)
	defer clear(buf)
	for n > 0 {
		got, err := s.r.Read(buf[:min(n, int64(len(buf)))])
		if n -= int64(got); err != nil && n > 0 {
			return false
		}
	}
	return true
}

// frameSize reads the extended length when it does not fit in the header.
func (s *socket) frameSize(length byte) (uint64, error) {
	switch length {
	case 126:
		var size uint16
		err := binary.Read(s.r, binary.BigEndian, &size)
		return uint64(size), err
	case 127:
		var size uint64
		err := binary.Read(s.r, binary.BigEndian, &size)
		return size, err
	default:
		return uint64(length), nil
	}
}

func (s *socket) send(b []byte) error {
	header := []byte{129}
	n := len(b)
	switch {
	case n < 126:
		header = append(header, 128|byte(n))
	case n <= 65535:
		header = binary.BigEndian.AppendUint16(append(header, 254), uint16(n))
	default:
		header = binary.BigEndian.AppendUint64(append(header, 255), uint64(n))
	}
	var mask [4]byte
	rand.Read(mask[:])
	for i := range b {
		b[i] ^= mask[i%4]
	}
	if _, err := s.Write(append(header, mask[:]...)); err != nil {
		return errPage
	}
	_, err := s.Write(b)
	return err
}

type object = map[string]any

// withValues writes each value as JSON does. It takes all the room at once:
// what grows leaves its old copy behind.
func withValues(message []byte, values [][]byte) []byte {
	const place, hex = `{"value":null}`, "0123456789abcdef"
	before, after, _ := bytes.Cut(message, []byte(place)) // in a text the quotes would be escaped
	room := len(message) + len(place)
	for _, v := range values {
		room += 6*len(v) + 3
	}
	b := append(make([]byte, 0, room), before...)
	b = append(b, `{"value":[`...)
	for i, v := range values {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, '"')
		for _, c := range v {
			switch {
			case c == '"' || c == '\\':
				b = append(b, '\\', c)
			case c < 0x20:
				b = append(b, '\\', 'u', '0', '0', hex[c>>4], hex[c&15])
			default:
				b = append(b, c)
			}
		}
		b = append(b, '"')
	}
	return append(append(b, `]}`...), after...)
}

func (s *socket) call(method string, params object, result any) error {
	return s.callWith(method, params, nil, result)
}

// callWith puts values into the message where params has {"value": nil}. The
// message is the only copy of them, and is overwritten once it is sent.
func (s *socket) callWith(method string, params object, values [][]byte, result any) error {
	s.seq++
	b, e := json.Marshal(object{"id": s.seq, "method": method, "params": params})
	if e != nil {
		return errPage
	}
	if values != nil {
		b = withValues(b, values)
	}
	defer clear(b)
	if s.SetDeadline(time.Now().Add(5*time.Second)) != nil || s.send(b) != nil {
		return errPage
	}
	for {
		raw, e := s.receive()
		var reply struct {
			ID             int
			Method         string
			Result, Params json.RawMessage
		}
		if e != nil {
			return errPage
		}
		// What the browser says of a form it sends has the filled values too.
		e = json.Unmarshal(raw, &reply)
		clear(raw)
		if e != nil {
			return errPage
		}
		if reply.ID == s.seq {
			return json.Unmarshal(reply.Result, result)
		}
		if reply.ID == 0 && s.event != nil {
			s.event(reply.Method, reply.Params)
		}
		clear(reply.Params)
	}
}
