package gate

import (
	"bufio"
	"bytes"
	"errors"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
)

// maxHead is the most bytes the head of a request or of a reply may have,
// with its first line and the empty one.
const maxHead = 16 << 10

// errRefused is a message the gate doesn't take. It never says what was in it.
var errRefused = errors.New("refused")

// readHead reads up to the empty line and not a byte further. Lines end with
// CRLF and neither half of it stands alone, so nobody down the line can read
// other lines than the gate does. With an error comes what was read so far.
func readHead(r *bufio.Reader) ([]byte, error) {
	var b []byte
	var last byte
	for len(b) < maxHead {
		c, err := r.ReadByte()
		if err != nil {
			return b, err
		}
		if (c == '\n') != (last == '\r') {
			return b, errRefused
		}
		b, last = append(b, c), c
		if bytes.HasSuffix(b, []byte("\r\n\r\n")) {
			return b, nil
		}
	}
	return b, errRefused
}

// readRequest reads a request that has no body and asks for nothing special.
// Its URL is nil for a CONNECT.
func readRequest(r *bufio.Reader) (*http.Request, error) {
	head, err := readHead(r)
	if err != nil {
		return nil, err
	}
	first, rest, _ := bytes.Cut(head, []byte("\r\n"))
	line := strings.Split(string(first), " ")
	if len(line) != 3 || line[2] != "HTTP/1.1" {
		return nil, errRefused
	}
	header, ok := readHeader(rest)
	if !ok || len(header["Host"]) > 1 || !bare(header) {
		return nil, errRefused
	}
	q := &http.Request{Method: line[0], RequestURI: line[1], Proto: line[2], ProtoMajor: 1, ProtoMinor: 1,
		Header: header, Host: header.Get("Host"), Body: http.NoBody, Close: strings.EqualFold(header.Get("Connection"), "close")}
	header.Del("Host")
	if q.Method == http.MethodConnect {
		return q, nil
	}
	// A path of this service only: "//name/path" could be read as another one.
	if !strings.HasPrefix(q.RequestURI, "/") || strings.HasPrefix(q.RequestURI, "//") {
		return nil, errRefused
	}
	if q.URL, err = url.ParseRequestURI(q.RequestURI); err != nil {
		return nil, errRefused
	}
	return q, nil
}

// readHeader reads what it can also when it is not plain, so that it can be
// searched; nil when it can't be read at all.
func readHeader(b []byte) (_ http.Header, plain bool) {
	header, err := textproto.NewReader(bufio.NewReader(bytes.NewReader(b))).ReadMIMEHeader()
	if err != nil {
		return nil, false
	}
	plain = !bytes.Contains(b, []byte("\n ")) && !bytes.Contains(b, []byte("\n\t")) // one value over two lines
	for name := range header {
		if strings.Contains(name, " ") { // "Name : value", which Go lets pass
			plain = false
		}
	}
	return http.Header(header), plain
}

// bare is whether nothing in the header announces a body or another protocol.
func bare(header http.Header) bool {
	for _, name := range []string{"Transfer-Encoding", "Expect", "Upgrade"} {
		if len(header[name]) > 0 {
			return false
		}
	}
	length := header["Content-Length"]
	return len(length) == 0 || len(length) == 1 && length[0] == "0"
}
