package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// obj is a JSON object. The program speaks to two releases, so it reads
// answers by field name and never through one release's types.
type obj map[string]any

func (o obj) str(key string) string {
	s, _ := o[key].(string)
	return s
}

func (o obj) num(key string) int {
	n, _ := o[key].(float64)
	return int(n)
}

func (o obj) sub(key string) obj {
	m, _ := o[key].(map[string]any)
	return m
}

// failure is what an error answer says.
func (o obj) failure() string {
	if e := o.sub("error"); e != nil {
		return e.str("kind") + ": " + e.str("message")
	}
	return show(o)
}

// list is the objects of an array field.
func (o obj) list(key string) []obj {
	items, _ := o[key].([]any)
	out := make([]obj, 0, len(items))
	for _, it := range items {
		if m, ok := it.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// browser is how the calls name themselves, so sign-ins read as in Settings.
const browser = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"

// client calls one server. Calls that must work go through do, which writes
// a failure down and lets the rehearsal go on: every failure is a finding.
type client struct {
	base   string
	http   *http.Client
	report *report
	// release is the version the old apps say they are.
	release string
	// app calls as the phone app does, which names no page it comes from.
	app bool
}

func newClient(base string, r *report, release string) *client {
	return &client{base: base, report: r, release: release, http: &http.Client{Timeout: time.Minute, Transport: &http.Transport{MaxIdleConnsPerHost: 64}}}
}

// from is the client on another computer: the server limits some calls by
// address, and people don't all pair from one.
func (c *client) from(computer byte) *client {
	other := *c
	dial := &net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 1, computer)}}
	other.http = &http.Client{Timeout: time.Minute, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, address string) (net.Conn, error) {
			_, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			return dial.DialContext(ctx, "tcp4", "127.0.0.1:"+port)
		},
	}}
	return &other
}

// call sends one API call and returns the status and the body.
func (c *client) call(ctx context.Context, token, method, path string, body any) (int, []byte, error) {
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		in = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+"/api/v1"+path, in)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.app {
		req.Header.Set("User-Agent", "Cadenza/"+strings.TrimPrefix(c.release, "v")+" (Android)")
	} else {
		req.Header.Set("Origin", c.base)
		req.Header.Set("User-Agent", browser)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return c.send(req)
}

func (c *client) send(req *http.Request) (int, []byte, error) {
	res, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return res.StatusCode, b, err
}

// try is call for an answer whose status matters.
func (c *client) try(ctx context.Context, token, method, path string, body any) (int, obj) {
	status, b, err := c.call(ctx, token, method, path, body)
	if err != nil {
		return 0, obj{"no answer": err.Error()}
	}
	var out obj
	if json.Unmarshal(b, &out) != nil {
		out = obj{"not JSON": string(b)}
	}
	return status, out
}

// do is a call that must work.
func (c *client) do(ctx context.Context, token, method, path string, body any) obj {
	status, out := c.try(ctx, token, method, path, body)
	if status < 200 || status > 299 {
		c.report.problem("%s %s answered %d: %s", method, namelessPath(path), status, clip(out.failure(), 300))
		return obj{}
	}
	return out
}

// get is a page or file by its address, without signing in.
func (c *client) get(ctx context.Context, address string) (int, []byte) {
	if strings.HasPrefix(address, "/") {
		address = c.base + address
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, []byte(err.Error())
	}
	status, b, err := c.send(req)
	if err != nil {
		return 0, []byte(err.Error())
	}
	return status, b
}

// put stores a file at a signed upload address.
func (c *client) put(ctx context.Context, up obj, data []byte) error {
	address := up.str("url")
	if strings.HasPrefix(address, "/") {
		address = c.base + address
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, address, bytes.NewReader(data))
	if err != nil {
		return err
	}
	for k := range up.sub("headers") {
		req.Header.Set(k, up.sub("headers").str(k))
	}
	status, b, err := c.send(req)
	if err != nil {
		return err
	}
	if status > 299 {
		return fmt.Errorf("%d %s", status, clip(string(b), 200))
	}
	return nil
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// each runs fn for 0 to n-1, some at a time.
func each(n int, fn func(i int)) {
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(workers, n) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				fn(i)
			}
		}()
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}
