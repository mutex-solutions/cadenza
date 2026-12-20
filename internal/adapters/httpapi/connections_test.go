package httpapi_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Connecting by code (round 1: no pasted keys): Home asks the Public server,
// Ana confirms the same code there, and Home ends up publishing to her
// account with a key nobody saw.
func TestConnectBySourceCodeOverHTTP(t *testing.T) {
	w := newWorld(t)
	var start spec.ConnectionStart
	w.home.mustCall(t, "POST", "/api/v1/connections", w.owner, spec.ConnectionStartInput{URL: w.host.srv.URL}, &start)
	if start.Code == "" || start.Status != "pending" || start.ConfirmURL == "" {
		t.Fatalf("start: %+v", start)
	}
	var pending spec.PendingConnection
	w.host.mustCall(t, "GET", "/api/v1/connections/pending/"+start.Code, w.ana, nil, &pending)
	if pending.Name == "" {
		t.Fatalf("pending: %+v", pending)
	}
	var still spec.ConnectionStart
	w.home.mustCall(t, "GET", "/api/v1/connections/"+start.ID, w.owner, nil, &still)
	if still.Status != "pending" {
		t.Fatalf("before confirming: %+v", still)
	}
	var ok spec.ConnectionApproved
	w.host.mustCall(t, "POST", "/api/v1/connections/approve", w.ana, spec.ConnectionCodeInput{Code: start.Code}, &ok)
	var done spec.ConnectionStart
	w.home.mustCall(t, "GET", "/api/v1/connections/"+start.ID, w.owner, nil, &done)
	if done.Status != "connected" || done.HostID == "" {
		t.Fatalf("after confirming: %+v", done)
	}
	// The new connection publishes: a copy lands on Ana's account.
	var pub spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, spec.PublishInput{HostID: done.HostID}, &pub)
	if pub.ID == "" || pub.HostID != done.HostID {
		t.Fatalf("publish through the connection: %+v", pub)
	}
	// A code works once.
	if code, _ := w.host.call(t, "POST", "/api/v1/connections/approve", w.ana, spec.ConnectionCodeInput{Code: start.Code}, nil); code != 404 {
		t.Fatalf("second approve: %d", code)
	}
}
