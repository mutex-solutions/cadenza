package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// The report form's answers on a page with many reports: an abuse report is
// only counted and says so, a copyright notice is stored, and one that can't be
// is refused with the operator's address.
func TestTheReportFormSaysWhatItDidNotKeep(t *testing.T) {
	s, srv := splitServer(t, map[string]string{"CADENZA_SUPPORT_URL": "mailto:help@example.com"})
	fill := func(reason string, times int) {
		t.Helper()
		for range times {
			if _, err := s.legal.Report(t.Context(), legal.ReportInput{URL: apiURL + "/s/x", Reason: reason, Name: "Ana",
				Email: "ana@example.com", Details: "d", GoodFaith: true, Accurate: true, Signature: "Ana"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	send := func(reason string, out any) int {
		t.Helper()
		body, err := json.Marshal(spec.ReportInput{URL: apiURL + "/s/x", Reason: reason, Name: "Ana", Email: "ana@example.com",
			Details: "d", GoodFaith: true, Accurate: true, Signature: "Ana"})
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.Post(srv.URL+"/api/v1/reports", "application/json", strings.NewReader(string(body)))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
		return res.StatusCode
	}
	fill(legal.ReasonOther, 20)
	var counted, stored spec.ReportOutput
	if code := send(spec.ReasonMalware, &counted); code != 200 || counted.Status != spec.ReportCounted {
		t.Fatalf("the 21st abuse report: %d %+v", code, counted)
	}
	if code := send(spec.ReasonCopyright, &stored); code != 200 || stored.Status != spec.ReportReceived || stored.ID == counted.ID {
		t.Fatalf("a copyright notice after 20 reports: %d %+v", code, stored)
	}
	fill(legal.ReasonCopyright, 199)
	var refused struct {
		Error struct{ Message, Fix string }
	}
	if code := send(spec.ReasonCopyright, &refused); code != 409 || !strings.Contains(refused.Error.Message, "not stored") ||
		!strings.Contains(refused.Error.Fix, "help@example.com") {
		t.Fatalf("the 201st notice: %d %+v", code, refused)
	}
}
