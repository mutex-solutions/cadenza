package hostclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/pkg/transfer"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// timeout bounds one call to a host; file transfers get their own.
const (
	timeout     = 30 * time.Second
	FileTimeout = 5 * time.Minute // the longest a file copy may stall
	maxErrBody  = 64 << 10
	// maxResponseBody bounds every JSON answer a share host sends.
	maxResponseBody = 4 << 20
)

// The paths of the host's incoming-* calls (spec.SharingEndpoints); the
// two-server tests in internal/e2e hold them to the contract.
const (
	pathUploads = "/api/v1/incoming/uploads"
	pathCopies  = "/api/v1/incoming/copies"
	pathHandle  = "/api/v1/incoming/handle"
	// counterPath is the counter-notice form every taken-down page names,
	// also one that no longer links to it.
	counterPath = "/report/counter?id=rp_"
	// pageRobots is the X-Robots-Tag of every Cadenza page (publicpage).
	pageRobots = "noindex, nofollow"
	// copyHeader names the copy's id on the host to its page, and a page that
	// is only hidden answers with stateHeader (publicpage).
	copyHeader  = "Cadenza-Copy"
	stateHeader = "Cadenza-Copy-State"
	stateHidden = "hidden"
	stateOff    = "off"
)

// uploadRequest is the contract's UploadRequest.
type uploadRequest struct {
	Files []media.FileRef `json:"files"`
}

// errorBody is the contract's Error.
type errorBody struct {
	Error struct {
		Kind       string   `json:"kind"`
		Message    string   `json:"message"`
		Fix        string   `json:"fix"`
		Reason     string   `json:"reason"`
		Free       []string `json:"free"`
		RetryAfter int      `json:"retry_after"` // seconds
	} `json:"error"`
}

// Client calls share hosts.
type Client struct {
	// HTTP reaches share hosts and their uploads: addresses a person typed
	// or a host sent, so production passes a safedial client.
	HTTP *http.Client
	// Own reads this server's own signed file links.
	Own     *http.Client
	Version string // sent as the User-Agent
	places  knownPlaces
}

// New returns a client that reaches hosts over hc (http.DefaultClient when
// nil) and reads this server's own links with http.DefaultClient.
func New(hc *http.Client, version string) *Client {
	if hc == nil {
		hc = http.DefaultClient
	}
	return &Client{HTTP: hc, Own: http.DefaultClient, Version: version}
}

var (
	_ sharing.Remote      = (*Client)(nil)
	_ sharing.PageRemote  = (*Client)(nil)
	_ sharing.LinkChecker = (*Client)(nil)
	_ sharing.NameReader  = (*Client)(nil)
)

// uploadResponse is the contract's UploadResponse.
type uploadResponse struct {
	files.UploadResponse
	KeepsIDs     bool `json:"keeps_ids"`
	SetsPages    bool `json:"sets_pages"`
	TellsPeople  bool `json:"tells_people"`
	MatchesEmail bool `json:"matches_email"`
	NoMail       bool `json:"no_mail"`
	Templates    bool `json:"templates,omitempty"`
	Drawings     bool `json:"drawings"`
	CopyLinks    bool `json:"copy_links"`
}

// Upload sends the files the host doesn't have yet, reading each from its
// signed link here and writing it to the host's signed upload. It reports
// whether the host keeps the ids of the copies it is sent.
func (c *Client) Upload(ctx context.Context, conn sharing.Conn, sources []sharing.FileSource) (bool, error) {
	refs := make([]media.FileRef, 0, len(sources))
	src := map[string]string{}
	for _, f := range sources {
		refs = append(refs, f.Ref)
		src[f.Ref.SHA256] = f.URL
	}
	var out uploadResponse
	if err := c.call(ctx, conn, http.MethodPost, pathUploads, uploadRequest{Files: refs}, &out); err != nil {
		return false, err
	}
	if len(out.Uploads) > len(refs) {
		return false, kernel.Unavailable("the source asked for more files than were offered")
	}
	if err := c.checkUploads(ctx, conn.URL, out.Uploads); err != nil {
		return false, err
	}
	for _, u := range out.Uploads {
		from, ok := src[u.SHA256]
		if !ok {
			return false, kernel.Unavailable("the source asked for a file that wasn't offered")
		}
		if err := c.copyFile(ctx, from, u); err != nil {
			return false, err
		}
	}
	return out.KeepsIDs, nil
}

// copyFile streams one file from its link here to the host's upload.
func (c *Client) copyFile(ctx context.Context, from string, to files.Upload) error {
	ctx, endSpan := tracework.Start(ctx, "server.copy")
	defer endSpan()
	ctx, watch := transfer.Watch(ctx, FileTimeout)
	defer watch.Stop()
	get, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return kernel.Internal(err, "read a file to copy")
	}
	res, err := c.Own.Do(get)
	if err != nil {
		return kernel.Unavailable("reading a file to copy failed: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return kernel.Unavailable("reading a file to copy failed: %s", statusOf(res))
	}
	method := to.Method
	if method == "" {
		method = http.MethodPut
	}
	put, err := http.NewRequestWithContext(ctx, method, to.URL, watch.Reader(res.Body))
	if err != nil {
		return kernel.Internal(err, "upload a file to the host")
	}
	put.ContentLength = res.ContentLength
	for k, v := range to.Headers {
		put.Header.Set(k, v)
	}
	upload := *c.HTTP
	upload.Timeout = 0 // The shared idle timer covers both ends of this copy.
	up, err := upload.Do(put)
	if err != nil {
		return kernel.Unavailable("uploading a file to the source failed: %v", err)
	}
	defer up.Body.Close()
	if up.StatusCode >= 300 {
		return kernel.Unavailable("the source refused a file: %s", statusOf(up))
	}
	return nil
}

// Create publishes a copy on the host.
func (c *Client) Create(ctx context.Context, conn sharing.Conn, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	var out sharing.IncomingCopyOutput
	if err := c.call(ctx, conn, http.MethodPost, pathCopies, in, &out); err != nil {
		out.Link = ""
		return out, err
	}
	var err error
	out.Link, err = c.pageLink(ctx, conn.URL, out.Link)
	if in.ID == "" {
		// This source would make another copy when it is asked again.
		return out, nil
	}
	return out, err
}

// Update replaces a copy on the host with a newer version.
func (c *Client) Update(ctx context.Context, conn sharing.Conn, id string, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	var out sharing.IncomingCopyOutput
	err := c.call(ctx, conn, http.MethodPost, pathCopies+"/"+id, in, &out)
	// The update is made; the copy keeps the link it was made with.
	out.Link, _ = c.pageLink(ctx, conn.URL, out.Link)
	return out, err
}

// Can asks what the host is able to do for this server, by offering no files.
// A host from before v0.3.5 refuses an empty list.
func (c *Client) Can(ctx context.Context, conn sharing.Conn) (sharing.ShareHostCan, error) {
	var out uploadResponse
	err := c.call(ctx, conn, http.MethodPost, pathUploads, uploadRequest{Files: []media.FileRef{}}, &out)
	if kernel.Is(err, kernel.KindInvalid) {
		return sharing.ShareHostCan{}, nil
	}
	return sharing.ShareHostCan{SetPages: out.SetsPages, Tell: out.TellsPeople, MatchEmail: out.MatchesEmail, NoMail: out.NoMail, CopyLinks: out.CopyLinks, Templates: out.Templates, Drawings: out.Drawings}, err
}

// SetPage ends a public copy on the host, switches it or gives it a new address.
func (c *Client) SetPage(ctx context.Context, conn sharing.Conn, id string, in sharing.IncomingCopySet) (sharing.IncomingCopyOutput, error) {
	var out sharing.IncomingCopyOutput
	if err := c.call(ctx, conn, http.MethodPost, pathCopies+"/"+id+"/set", in, &out); err != nil {
		out.Link = ""
		return out, err
	}
	var err error
	out.Link, err = c.pageLink(ctx, conn.URL, out.Link)
	return out, err
}

// TellPage has the host tell a person there about a public copy.
func (c *Client) TellPage(ctx context.Context, conn sharing.Conn, id string, in sharing.PageTellInput) (sharing.PageTold, error) {
	var out sharing.PageTold
	err := c.call(ctx, conn, http.MethodPost, pathCopies+"/"+id+"/tell", in, &out)
	return out, err
}

// Remove removes a copy on the host.
func (c *Client) Remove(ctx context.Context, conn sharing.Conn, id string) error {
	return c.call(ctx, conn, http.MethodDelete, pathCopies+"/"+id, nil, nil)
}

// SourceHandle asks the host how the key's account appears there.
func (c *Client) SourceHandle(ctx context.Context, conn sharing.Conn) (sharing.SourceHandle, error) {
	var out sharing.SourceHandle
	err := c.call(ctx, conn, http.MethodGet, pathHandle, nil, &out)
	return out, err
}

// CheckLink reads a copy's link signed out. A proxy answers 404 too while the
// server behind it is down, and 451 for its own reasons, so only Cadenza's
// pages count: they carry X-Robots-Tag (publicpage), and a taken-down one
// names the counter-notice form. A source answers that before anything else, so
// its page, or its sign-in page for a copy sent to a person, says that the copy
// is not taken down. A page hidden while its account is suspended
// answers 404 as well; it says so only to who names the copy's id.
func (c *Client) CheckLink(ctx context.Context, link, copyID string) (sharing.LinkState, error) {
	ctx, endSpan := tracework.Start(ctx, "server.check")
	defer endSpan()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return sharing.LinkUnknown, kernel.Invalid("the copy's link is not usable: %v", err)
	}
	req.Header.Set("User-Agent", "cadenza-server/"+c.Version)
	if copyID != "" {
		req.Header.Set(copyHeader, copyID)
	}
	hc := *c.HTTP
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := hc.Do(req)
	if err != nil {
		return sharing.LinkUnknown, kernel.Unavailable("can't reach the source: %v", err)
	}
	defer res.Body.Close()
	switch {
	case (res.StatusCode == http.StatusOK || res.StatusCode == http.StatusUnauthorized) && slices.Contains(res.Header.Values("X-Robots-Tag"), pageRobots):
		return sharing.LinkUp, nil
	case res.StatusCode == http.StatusNotFound && res.Header.Get("X-Robots-Tag") != "":
		if res.Header.Get(stateHeader) == stateHidden {
			return sharing.LinkHidden, nil
		}
		return sharing.LinkGone, nil
	case res.StatusCode == http.StatusForbidden && res.Header.Get(stateHeader) == stateOff:
		return sharing.LinkShut, nil
	case res.StatusCode == http.StatusUnavailableForLegalReasons:
		body, err := io.ReadAll(io.LimitReader(res.Body, maxErrBody))
		if err != nil {
			return sharing.LinkUnknown, kernel.Unavailable("reading the source's answer failed: %v", err)
		}
		if bytes.Contains(body, []byte(counterPath)) {
			return sharing.LinkTakenDown, nil
		}
	}
	return sharing.LinkUnknown, nil
}

// call sends one JSON request to the host and decodes the answer. The
// host's own errors keep their kind and words, so "not found" stays one.
func (c *Client) call(ctx context.Context, conn sharing.Conn, method, path string, in, out any) error {
	ctx, endSpan := tracework.Start(ctx, "server.call")
	defer endSpan()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return kernel.Internal(err, "encode a request to the host")
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(conn.URL, "/")+path, body)
	if err != nil {
		return kernel.Invalid("the source's address is not usable: %v", err)
	}
	if conn.Key != "" {
		req.Header.Set("Authorization", "Bearer "+conn.Key)
	}
	req.Header.Set("User-Agent", "cadenza-server/"+c.Version)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return kernel.Unavailable("can't reach the source: %v", err).WithFix("check the source is up and its address in Settings → Sharing")
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return hostError(res)
	}
	if out == nil {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBody+1))
	if err != nil {
		return kernel.Unavailable("reading the source's answer failed: %v", err)
	}
	if len(raw) > maxResponseBody {
		return kernel.Unavailable("the source sent an answer larger than %d MB", maxResponseBody>>20)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return kernel.Unavailable("the source sent an answer that isn't Cadenza's: %v", err)
	}
	return nil
}

// statusOf is an answer's status in our words: a server may write its own.
func statusOf(res *http.Response) string {
	return strings.TrimSpace(strconv.Itoa(res.StatusCode) + " " + http.StatusText(res.StatusCode))
}

// hostError turns the host's error answer into a kernel error of the same kind.
func hostError(res *http.Response) error {
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxErrBody))
	if err != nil {
		return kernel.Unavailable("the source answered %s", statusOf(res))
	}
	var e errorBody
	if json.Unmarshal(raw, &e) != nil || e.Error.Kind == "" {
		return kernel.Unavailable("the source answered %s", statusOf(res))
	}
	msg := fmt.Sprintf("the source says: %s", e.Error.Message)
	ke := &kernel.Error{Kind: kernel.Kind(e.Error.Kind), Msg: msg, Fix: e.Error.Fix, Reason: e.Error.Reason, Free: e.Error.Free, RetryAfter: time.Duration(e.Error.RetryAfter) * time.Second,
		Log: "the source answered " + statusOf(res)}
	if kernel.DatabaseAway(ke) {
		ke.Reason = "" // it is about a server's own database, and that isn't this one's
	}
	switch ke.Kind {
	case kernel.KindUnauthorized:
		// The host refused this server's key, not the person's sign-in here:
		// its own words are about keys, which people never see.
		ke.Kind, ke.Msg = kernel.KindForbidden, "that source no longer takes copies from here: it was disconnected there"
		ke.Fix = "connect it again in Settings → Sharing"
		return &sharing.KeyRefused{Err: ke}
	case kernel.KindInternal, kernel.KindOutdated:
		ke.Kind = kernel.KindUnavailable
	}
	return ke
}
