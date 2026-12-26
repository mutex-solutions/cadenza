package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

// requestTimeout bounds one call, so an overloaded server shows up as errors
// instead of a hung benchmark.
const requestTimeout = 30 * time.Second

// Call is one HTTP request to the API.
type Call struct {
	Method string
	Path   string
	Token  string
	Body   any
	// From is the source address, for calls rate-limited per address
	// (pairing, login); empty means the default.
	From string
	// Then gets the body of a call that succeeded, for what a later call needs from it.
	Then func(body []byte)
}

// statusError is a call the server answered with a status of 300 or more.
type statusError struct {
	status int
	text   string
}

func (e *statusError) Error() string { return e.text }

// Client sends calls to one server.
type Client struct {
	base string
	http *http.Client

	mu     sync.Mutex
	byAddr map[string]*http.Client
}

// NewClient returns a client for the server at base with room for many
// concurrent connections.
func NewClient(base string) *Client {
	return &Client{base: base, http: newHTTPClient(nil), byAddr: map[string]*http.Client{}}
}

func (c *Client) from(addr string) *http.Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	hc, ok := c.byAddr[addr]
	if !ok {
		hc = newHTTPClient(&net.TCPAddr{IP: net.ParseIP(addr)})
		c.byAddr[addr] = hc
	}
	return hc
}

func newHTTPClient(local net.Addr) *http.Client {
	d := &net.Dialer{Timeout: 5 * time.Second, LocalAddr: local}
	t := &http.Transport{DialContext: d.DialContext, MaxIdleConns: 512, MaxIdleConnsPerHost: 512, IdleConnTimeout: 30 * time.Second}
	return &http.Client{Transport: t, Timeout: requestTimeout}
}

// CloseIdle closes kept-alive connections, so goroutine and connection
// counts can settle.
func (c *Client) CloseIdle() {
	c.http.CloseIdleConnections()
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, hc := range c.byAddr {
		hc.CloseIdleConnections()
	}
}

// Do sends call, decodes a JSON response into out (when not nil) and returns
// how long it took. A status of 300 or more is an error.
func (c *Client) Do(ctx context.Context, call Call, out any) (time.Duration, error) {
	req, err := c.request(ctx, call)
	if err != nil {
		return 0, err
	}
	hc := c.http
	if call.From != "" {
		hc = c.from(call.From)
	}
	began := time.Now()
	res, err := hc.Do(req)
	if err != nil {
		return time.Since(began), err
	}
	defer res.Body.Close()
	// Time the entire transfer, not the cost of growing a throwaway buffer
	// in the same Go heap as the server.
	if res.StatusCode < 300 && call.Then == nil && out == nil {
		_, err = io.Copy(io.Discard, res.Body)
		return time.Since(began), err
	}
	raw, err := io.ReadAll(res.Body)
	took := time.Since(began)
	if err != nil {
		return took, err
	}
	if res.StatusCode >= 300 {
		return took, &statusError{status: res.StatusCode, text: fmt.Sprintf("%s %s: %d %s", call.Method, call.Path, res.StatusCode, bytes.TrimSpace(raw))}
	}
	if call.Then != nil {
		call.Then(raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return took, fmt.Errorf("%s %s: %w", call.Method, call.Path, err)
		}
	}
	return took, nil
}

func (c *Client) request(ctx context.Context, call Call) (*http.Request, error) {
	return newRequest(ctx, c.base, call)
}

// newRequest builds the request for call against base ("" for a request
// handed straight to a handler).
func newRequest(ctx context.Context, base string, call Call) (*http.Request, error) {
	var body io.Reader
	if call.Body != nil {
		b, err := json.Marshal(call.Body)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, call.Method, base+call.Path, body)
	if err != nil {
		return nil, err
	}
	if base == "" {
		req.Host = "localhost" // the server answers only on its own host names
	}
	req.Header.Set("Content-Type", "application/json")
	if call.Token != "" {
		req.Header.Set("Authorization", "Bearer "+call.Token)
	}
	return req, nil
}
