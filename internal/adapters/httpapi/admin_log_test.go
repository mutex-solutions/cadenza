package httpapi_test

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Without a query the admins' log comes whole, as older web apps ask for it.
// With a limit it comes a page at a time: each page's next leads to the
// following one, and the pages together are the whole log.
func TestTheAdminLogComesAPageAtATime(t *testing.T) {
	e := testkit.New(t)
	owner, tok := e.Public(t)
	mai, _ := e.Member(t, "mai@example.com", account.RoleMember)
	h := harnessFor(t, e, nil)
	for i := range 4 {
		must(t, e.Accounts.SetQuota(ctx, owner, mai, account.QuotaInput{MaxArtifacts: int64(i + 1)}))
	}
	var all spec.AdminLog
	if code, body := h.call(t, "GET", "/api/v1/admin/log", tok, nil, &all); code != http.StatusOK {
		t.Fatalf("without a query: %d %+v", code, body)
	}
	if len(all.Items) < 5 || all.Next != "" {
		t.Fatalf("without a query: %d entries, next %q", len(all.Items), all.Next)
	}
	var got []spec.AdminAction
	path := "/api/v1/admin/log?limit=2"
	for range len(all.Items) {
		var page spec.AdminLog
		if code, body := h.call(t, "GET", path, tok, nil, &page); code != http.StatusOK {
			t.Fatalf("%s: %d %+v", path, code, body)
		}
		if len(page.Items) > 2 {
			t.Fatalf("%s gave %d entries", path, len(page.Items))
		}
		got = append(got, page.Items...)
		if page.Next == "" {
			break
		}
		path = "/api/v1/admin/log?limit=2&cursor=" + page.Next
	}
	if !reflect.DeepEqual(got, all.Items) {
		t.Errorf("the pages give\n%+v\nthe whole log is\n%+v", got, all.Items)
	}
	for _, query := range []string{"limit=x", "limit=201", "limit=-1", "cursor=zz"} {
		if code, _ := h.call(t, "GET", "/api/v1/admin/log?"+query, tok, nil, nil); code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", query, code)
		}
	}
}
