package storetest

import (
	"bytes"
	"context"
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// uploads is the client that files are sent with, and only that. The end of any
// httptest server also ends the idle connections of http.DefaultClient, and a
// connection counts as idle a moment before its answer is handed over: tests
// that run beside each other would end each other's uploads there.
var uploads = &http.Client{Transport: &http.Transport{}}

// send uploads data through a signed link and returns the answer's status.
func send(ctx context.Context, up files.Upload, data []byte) (int, error) {
	req, err := http.NewRequestWithContext(ctx, up.Method, up.URL, bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	for k, v := range up.Headers {
		req.Header.Set(k, v)
	}
	res, err := uploads.Do(req)
	if err != nil {
		return 0, err
	}
	return res.StatusCode, res.Body.Close()
}
