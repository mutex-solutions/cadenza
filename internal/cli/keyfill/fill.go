// Package keyfill pins one local Chromium tab and writes only to its checked top document.
package keyfill

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"time"

	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

//go:embed fill.js
var script string

// Page owns a persistent connection, never reconnected by target number.
type Page struct {
	*socket
	plan        w.Request
	doc, loader string
}

// Result distinguishes no write, a partial write and a lost reply.
type Result struct {
	Checked, Filled, Unknown bool
	Submitted                bool // filled, and its button pressed too
	Wrote                    int
	Reason                   string // one of reasons, never the page's words
	Fits                     int    // how many fields would fit, where not one is meant
}

// maxFits is the highest number of fields that is told.
const maxFits = 9

var reasons = []string{"", w.WrongSite, w.PageChanged, w.FieldMissing, w.FieldAmbiguous, w.FieldBlocked, w.FillFailed, w.Expired}

var targetID = regexp.MustCompile(`^[a-fA-F0-9]{32}$`)

func origin(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || !w.CanonicalSite(u.Scheme+"://"+u.Host) {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// Pin connects directly to the sole matching page before approval.
func Pin(ctx context.Context, port string, r w.Request) (*Page, Result) {
	failed := Result{Reason: w.PageChanged}
	if !isPort(port) || !w.CanonicalSite(r.Site) {
		return nil, failed
	}
	return pin(ctx, "127.0.0.1:"+port, r)
}

func pin(ctx context.Context, addr string, r w.Request) (*Page, Result) {
	failed := Result{Reason: w.PageChanged}
	var pages []struct{ ID, Type, URL string }
	if ask(ctx, addr, "/json/list", &pages) != nil {
		return nil, failed
	}
	id := ""
	for _, t := range pages {
		if t.Type == "page" && origin(t.URL) == r.Site {
			if id != "" || !targetID.MatchString(t.ID) {
				return nil, failed
			}
			id = t.ID
		}
	}
	if id == "" {
		return nil, Result{Reason: w.WrongSite}
	}
	s, e := connect(addr, id)
	if e != nil {
		return nil, failed
	}
	p := &Page{socket: s, plan: r}
	result := p.Prepare(true)
	if !result.Checked {
		_ = p.Close()
		return nil, result
	}
	return p, result
}

func isPort(port string) bool {
	n, err := strconv.ParseUint(port, 10, 16)
	return err == nil && n > 0 && strconv.FormatUint(n, 10) == port
}

// errOther is an answer that no browser gives: another program has the port.
var errOther = errors.New("not a browser")

// ask reads what the browser says of itself.
func ask(ctx context.Context, addr, path string, reply any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+addr+path, nil)
	if err != nil {
		return err
	}
	client := http.Client{
		Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errOther
	}
	text, err := io.ReadAll(io.LimitReader(resp.Body, maxMessage))
	if err != nil {
		return err
	}
	if json.Unmarshal(text, reply) != nil {
		return errOther
	}
	return nil
}

func (p *Page) document(fresh bool) Result {
	var tree struct {
		FrameTree struct {
			Frame struct{ ID, LoaderID, SecurityOrigin, URL string }
		}
	}
	fail := Result{Reason: w.PageChanged}
	if p.call("Page.getFrameTree", object{}, &tree) != nil {
		return fail
	}
	f := tree.FrameTree.Frame
	if origin(f.URL) != p.plan.Site || f.SecurityOrigin != p.plan.Site {
		return Result{Reason: w.WrongSite}
	}
	if !fresh {
		if f.LoaderID != p.loader {
			return fail
		}
		return Result{Checked: true}
	}
	var world struct{ ExecutionContextID int }
	var doc struct{ Result struct{ ObjectID string } }
	if f.LoaderID == "" ||
		p.call("Page.createIsolatedWorld", object{"frameId": f.ID}, &world) != nil || world.ExecutionContextID == 0 ||
		p.call("Runtime.evaluate", object{"contextId": world.ExecutionContextID, "expression": "document"}, &doc) != nil || doc.Result.ObjectID == "" {
		return fail
	}
	p.doc, p.loader = doc.Result.ObjectID, f.LoaderID
	return Result{Checked: true}
}

// Prepare may bind a new document only for an explicitly repeated timed fill.
func (p *Page) Prepare(fresh bool) Result {
	r := p.document(fresh)
	if !r.Checked || p.plan.IsPasskey() { // no field to find for a passkey
		return r
	}
	return p.invoke(nil)
}

// Fill checks the same document again after authorization.
func (p *Page) Fill(values [][]byte, ready func() bool) Result {
	if r := p.document(false); !r.Checked {
		return r
	}
	if !ready() {
		return Result{Reason: w.Expired}
	}
	return p.invoke(values)
}

func (p *Page) invoke(values [][]byte) Result {
	// The values take the place of the one null, once the rest is written.
	args := []object{{"value": p.plan.Site}, {"value": p.plan.Fields}, {"value": p.plan.Submit}, {"value": nil}}
	var reply struct{ Result struct{ Value Result } }
	err := p.callWith("Runtime.callFunctionOn", object{"objectId": p.doc, "functionDeclaration": script, "arguments": args, "returnByValue": true}, values, &reply)
	r := reply.Result.Value
	r.Fits = max(0, min(r.Fits, maxFits))
	if err != nil || !slices.Contains(reasons, r.Reason) || !r.Checked && !r.Filled && r.Reason == "" {
		return Result{Unknown: values != nil, Reason: w.PageChanged}
	}
	return r
}
