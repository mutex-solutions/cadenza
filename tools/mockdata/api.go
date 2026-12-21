package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// api calls the server's HTTP API as one signed-in person (the owner or a member).
type api struct {
	base  string // http://127.0.0.1:port
	token string
	http  *http.Client
}

// browserAgent makes a seeded sign-in read like a real one in Settings → Clients ("Firefox on Linux").
const browserAgent = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"

func newAPI(base, token string) *api {
	return &api{base: strings.TrimRight(base, "/"), token: token, http: &http.Client{Timeout: time.Minute}}
}

// request is one API call, built apart from sending it so tests can check it.
type request struct {
	Method string
	Path   string // under /api/v1
	Body   any
}

func (r request) String() string { return r.Method + " /api/v1" + r.Path }

// do sends req and decodes the answer into out (if not nil).
func (a *api) do(ctx context.Context, req request, out any) error {
	var body io.Reader
	if req.Body != nil {
		b, err := json.Marshal(req.Body)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	hr, err := http.NewRequestWithContext(ctx, req.Method, a.base+"/api/v1"+req.Path, body)
	if err != nil {
		return err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Origin", a.base)
	hr.Header.Set("User-Agent", browserAgent)
	if a.token != "" {
		hr.Header.Set("Authorization", "Bearer "+a.token)
	}
	res, err := a.http.Do(hr)
	if err != nil {
		return fmt.Errorf("%s: %w", req, err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s: %d %s", req, res.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("%s: %w", req, err)
		}
	}
	return nil
}

// fileRef is the reference the server stores for a generated file.
func fileRef(name string, data []byte) media.FileRef {
	sum := sha256.Sum256(data)
	return media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Type: contentType(name), Name: name}
}

// upload stores generated files through signed upload links and returns their refs.
func (a *api) upload(ctx context.Context, names []string) ([]media.FileRef, error) {
	if len(names) == 0 {
		return nil, nil
	}
	refs := make([]media.FileRef, 0, len(names))
	bodies := map[string][]byte{}
	for _, n := range names {
		data, err := makeFile(n, "")
		if err != nil {
			return nil, fmt.Errorf("generate %s: %w", n, err)
		}
		ref := fileRef(n, data)
		refs = append(refs, ref)
		bodies[ref.SHA256] = data
	}
	var out spec.UploadResponse
	if err := a.do(ctx, request{"POST", "/uploads", spec.UploadRequest{Files: refs}}, &out); err != nil {
		return nil, err
	}
	for _, up := range out.Uploads {
		if err := a.put(ctx, up, bodies[up.SHA256]); err != nil {
			return nil, err
		}
	}
	return refs, nil
}

func (a *api) put(ctx context.Context, up spec.Upload, data []byte) error {
	u := up.URL
	if strings.HasPrefix(u, "/") {
		u = a.base + u
	}
	method := up.Method
	if method == "" {
		method = http.MethodPut
	}
	hr, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(data))
	if err != nil {
		return err
	}
	for _, k := range slices.Sorted(maps.Keys(up.Headers)) {
		hr.Header.Set(k, up.Headers[k])
	}
	res, err := a.http.Do(hr)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		raw, _ := io.ReadAll(res.Body)
		return fmt.Errorf("upload %s: %d %s", up.SHA256[:8], res.StatusCode, raw)
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }
