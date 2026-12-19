package access_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// A locked app is told to use the browser: its emails have no link.
func TestEmailCodeLockoutTellsTheAppToUseTheBrowser(t *testing.T) {
	e := codeEnv(t)
	app := access.Client{IP: "198.51.100.9"}
	var err error
	for range 2 {
		s, err2 := e.sg.EmailLink(ctx, app, codeAddr, appKey)
		must(t, err2)
		code := mailCode(t, e.SigninMail)
		for range access.EmailCodeTries {
			_, err = e.sg.AppToken(ctx, app, access.AppTokenInput{Grant: access.GrantEmailCode, Attempt: s.Attempt, Code: otherCode(code), AppKey: appKey})
		}
	}
	if !kernel.Is(err, kernel.KindRateLimited) || !strings.Contains(err.Error(), "Continue") || strings.Contains(err.Error(), "open the link") {
		t.Fatalf("the app's lockout: %v", err)
	}
}
