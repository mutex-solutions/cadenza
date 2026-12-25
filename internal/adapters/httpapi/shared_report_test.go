package httpapi_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The sender updates a copy while its recipient reads the version before: the
// report says so all the way to the admin.
func TestAReportSaysTheVersionTheRecipientHadOpen(t *testing.T) {
	w := newWorld(t)
	_, admin := w.host.Owner(t)
	sent := w.send(t, "@bao")
	item := w.shared(t, w.bao)[0]
	path := "/api/v1/shared/" + item.ID
	w.host.mustCall(t, "POST", path+"/decide", w.bao, spec.ShareDecisionInput{Decision: spec.ShareAcceptOnce}, nil)
	w.post(t, "Changed", w.thread)
	w.home.mustCall(t, "POST", "/api/v1/copies/"+sent.ID+"/update", w.owner, nil, nil)
	w.host.mustCall(t, "POST", path+"/report", w.bao, spec.ShareReportInput{Version: 1}, nil)
	var list spec.AccountReportList
	w.host.mustCall(t, "GET", "/api/v1/admin/reports", admin, nil, &list)
	if len(list.Reports) != 1 {
		t.Fatalf("got %d reports", len(list.Reports))
	}
	var report spec.ReportView
	w.host.mustCall(t, "GET", "/api/v1/admin/reports/"+list.Reports[0].ID, admin, nil, &report)
	if report.SeenVersion != 1 {
		t.Fatalf("seen version %d, want 1", report.SeenVersion)
	}
}
