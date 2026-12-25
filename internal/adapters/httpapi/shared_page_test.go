package httpapi_test

import (
	"bufio"
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// A copy an admin hides after the server drew its page, and before the page
// listens for changes, is still heard of: the page names where to listen from.
func TestACopyPageHearsWhatChangedWhileItLoaded(t *testing.T) {
	w := newWorld(t)
	var sent spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/send", w.owner, spec.SendInput{To: "@bao", HostID: w.hostID}, &sent)
	var list spec.SharedList
	w.host.mustCall(t, "GET", "/api/v1/shared", w.bao, nil, &list)
	id := list.Items[0].ID
	w.host.mustCall(t, "POST", "/api/v1/shared/"+id+"/decide", w.bao, spec.ShareDecisionInput{Decision: sharingdomain.ShareAcceptOnce}, nil)

	code, body := w.page(t, sent.Link, w.bao)
	after := regexp.MustCompile(` data-copy="` + id + `" data-after="(\d+)"`).FindStringSubmatch(body)
	if code != http.StatusOK || after == nil {
		t.Fatalf("page %d doesn't say since when to listen: %s", code, body)
	}
	rep, err := w.host.Legal.Report(context.Background(), legal.ReportInput{URL: sent.Link, Reason: legal.ReasonPhishing, Name: "Bao",
		Email: "bao@example.com", Details: "asks for passwords"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.host.Legal.Decide(context.Background(), rep.ID, legal.DecideReportInput{Action: legal.ActionDisable}); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", w.host.srv.URL+"/api/v1/events/stream?after="+after[1], nil)
	req.Header.Set("Authorization", "Bearer "+w.bao)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	for sc := bufio.NewScanner(res.Body); sc.Scan(); {
		if l := sc.Text(); strings.Contains(l, sharingdomain.EventSharedChanged) && strings.Contains(l, id) {
			return
		}
	}
	t.Fatal("the page never heard that its copy was hidden")
}
