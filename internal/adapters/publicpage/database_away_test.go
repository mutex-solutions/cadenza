package publicpage

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// A page that can't be read because the database is away is a 503 and a
// warning; any other fault stays a 500 and an error in the log.
func TestAPageWhileTheDatabaseIsAway(t *testing.T) {
	away := kernel.Unavailable("the server's database is not available right now").WithReason(kernel.ReasonDatabaseAway)
	for _, c := range []struct {
		err   error
		code  int
		level string
	}{
		{away, http.StatusServiceUnavailable, "level=WARN"},
		{kernel.Internal(errors.New("no such column"), "read copy"), http.StatusInternalServerError, "level=ERROR"},
	} {
		var log bytes.Buffer
		p := New(Deps{Log: slog.New(slog.NewTextHandler(&log, nil))})
		page := httptest.NewRecorder()
		p.fail(page, c.err)
		file := httptest.NewRecorder()
		p.file(file, httptest.NewRequest("GET", "/p/x/files/y", nil), nil, c.err)
		if page.Code != c.code || file.Code != c.code || strings.Count(log.String(), c.level) != 2 {
			t.Errorf("%v: page %d, file %d, log %s", c.err, page.Code, file.Code, log.String())
		}
	}
}

// awaySettings is a database that is away when the sign-in settings are read.
type awaySettings struct{ access.Store }

func (awaySettings) SigninSettings(context.Context) ([]byte, error) {
	return nil, kernel.Unavailable("the server's database is not available right now").WithReason(kernel.ReasonDatabaseAway)
}

// Someone invited isn't sent to look at the email while the database is away.
func TestAnInviteWhileTheDatabaseIsAway(t *testing.T) {
	c := newAccountInvite(t, account.RoleMember)
	c.pages.d.Signin = access.NewSignin(access.SigninDeps{Store: awaySettings{c.e.Store.Access()}, Clock: c.e.Clock, Pub: c.e.Bus,
		Mailer: c.e.SigninMail, BaseURL: c.e.BaseURL, Gate: c.e.Accounts, Invites: c.e.Accounts})
	if w := c.post(c.e.BaseURL, c.csrf); w.Code != http.StatusServiceUnavailable || strings.Contains(w.Body.String(), "email delivery") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
