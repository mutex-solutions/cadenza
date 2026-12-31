package hostclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/safedial"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

var _ sharing.Connector = (*Client)(nil)

// The connection calls on a Public source (spec: connection-request, -poll).
const (
	pathConnRequests = "/api/v1/connections/requests"
	pathVersion      = "/api/v1/version"
)

// configAPI is the API address in a web app's /config.js, for a source whose
// web app and API are on different addresses.
var configAPI = regexp.MustCompile(`"apiUrl"\s*:\s*"(https?://[^"]+)"`)

// ResolveAPI finds a source's API from the address people know: the web
// address itself when it answers the API, else the API its web app names in
// /config.js. It says plainly when the address isn't a Cadenza server or is
// one in Local mode.
func (c *Client) ResolveAPI(ctx context.Context, webURL string) (string, error) {
	webURL = strings.TrimRight(strings.TrimSpace(webURL), "/")
	if u, err := url.Parse(webURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", kernel.Invalid("that isn't a web address").
			WithFix("enter the address you open the source at, such as https://cadenza.example.com")
	}
	v, ok, err := c.version(ctx, webURL)
	if errors.Is(err, safedial.ErrNotPublic) {
		return "", kernel.Invalid("that address is on a private network, so it can't hold public links").
			WithFix("connect a Public server on the internet")
	}
	if ok {
		return webURL, checkMode(v.Mode)
	}
	raw, err := c.get(ctx, webURL+"/config.js")
	if err == nil {
		if m := configAPI.FindSubmatch(raw); m != nil {
			api := strings.TrimRight(string(m[1]), "/")
			if v, ok, _ := c.version(ctx, api); ok {
				return api, checkMode(v.Mode)
			}
		}
	}
	return "", kernel.Invalid("no Cadenza server answered at %s", webURL).
		WithFix("check the address: it's the one you open the source at in a browser")
}

func checkMode(mode string) error {
	if mode == "local" {
		return kernel.Conflict("that server is in Local mode, so it can't hold copies for other servers").
			WithFix("connect a Public server instead")
	}
	return nil
}

// version is the part of the contract's Version that is used here.
type version struct {
	Server  string      `json:"server"`
	Mode    string      `json:"mode"`
	LinksAt *linkPlaces `json:"links_at"`
}

// version reads what the server at base says it is; ok is false when the
// address doesn't answer as a Cadenza API.
func (c *Client) version(ctx context.Context, base string) (v version, ok bool, err error) {
	raw, err := c.get(ctx, base+pathVersion)
	if err != nil {
		return version{}, false, err
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return version{}, false, err
	}
	return v, v.Server != "", nil
}

func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	ctx, endSpan := tracework.Start(ctx, "server.get")
	defer endSpan()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "cadenza-server/"+c.Version)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, kernel.Unavailable("%s answered %s", url, statusOf(res))
	}
	return io.ReadAll(io.LimitReader(res.Body, 64<<10))
}

type connRequestBody struct {
	Name string `json:"name"`
}

type connRequestAnswer struct {
	ID         string `json:"id"`
	Code       string `json:"code"`
	Secret     string `json:"secret"`
	Expires    int64  `json:"expires"`
	ConfirmURL string `json:"confirm_url"`
}

// RequestConnection asks the source to hold this server's copies.
func (c *Client) RequestConnection(ctx context.Context, apiURL, name string) (sharing.ConnectionRequestOutput, error) {
	var out connRequestAnswer
	if err := c.call(ctx, sharing.Conn{URL: apiURL}, http.MethodPost, pathConnRequests, connRequestBody{Name: name}, &out); err != nil {
		return sharing.ConnectionRequestOutput{}, err
	}
	// The apps open this address, so it is a page of the source or nothing.
	u, ok := webLink(out.ConfirmURL, confirmPath)
	err := errElsewhere
	if ok {
		err = c.isOf(ctx, apiURL, u, pagesOf)
	}
	if errors.Is(err, errElsewhere) {
		return sharing.ConnectionRequestOutput{}, kernel.Unavailable("the source sent the address of another server to confirm at").
			WithFix("check the address, or connect another source")
	} else if err != nil {
		return sharing.ConnectionRequestOutput{}, err
	}
	return sharing.ConnectionRequestOutput{ID: out.ID, Code: out.Code, Secret: out.Secret,
		Expires: time.UnixMilli(out.Expires), ConfirmURL: out.ConfirmURL}, nil
}

type connPollBody struct {
	Secret string `json:"secret"`
}

type connPollAnswer struct {
	Status  string `json:"status"`
	Token   string `json:"token"`
	Account string `json:"account"`
}

// PollConnection asks whether the source's owner confirmed; the key comes once.
func (c *Client) PollConnection(ctx context.Context, apiURL, id, secret string) (sharing.ConnectionPollOutput, error) {
	var out connPollAnswer
	err := c.call(ctx, sharing.Conn{URL: apiURL}, http.MethodPost, pathConnRequests+"/"+id+"/poll", connPollBody{Secret: secret}, &out)
	return sharing.ConnectionPollOutput{Status: out.Status, Token: out.Token, Account: out.Account}, err
}
