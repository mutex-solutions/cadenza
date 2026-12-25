package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// testOneSetting: people changing different settings at the same moment all
// get their way, for signing in and for notifications.
func signinTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"OneSetting":           testOneSetting,
		"OwnerPasskeysRemoved": testOwnerPasskeysRemoved,
	}
}

func testOneSetting(t *testing.T, s Store) {
	t.Helper()
	clock, on, off := kernel.NewFakeClock(t0), true, false
	sg := access.NewSignin(access.SigninDeps{Store: s.Access(), Clock: clock, Pub: eventlog.NewBus(0)})
	admin := &accessdomain.Principal{Owner: owner, Role: accessdomain.RoleOwner}
	must(t, access.NewService(s.Access(), clock, eventlog.NewBus(0)).Setup(ctx, "correct horse battery"))
	signin := []access.SigninSettingsChange{{EmailLink: &off}, {Password: &on}, {SSO: &access.SSOSettingsView{Name: "Acme"}}}
	errs := make([]error, len(signin))
	concurrently(len(signin), func(i int) { _, errs[i] = sg.ChangeSettings(ctx, admin, signin[i]) })
	for _, err := range errs {
		must(t, err)
	}
	st, err := sg.Settings(ctx)
	must(t, err)
	if !st.Passkey || st.EmailLink || !st.Password || st.SSO.Name != "Acme" {
		t.Fatalf("sign-in settings = %+v, sso %+v", st, st.SSO)
	}

	n := notify.NewService(notify.Deps{Repo: s.Notify(), Clock: clock})
	end := "06:00"
	kinds := []notifydomain.PreferencesChange{{Question: &off}, {Publish: &off}, {Quiet: notifydomain.QuietHoursChange{On: &on}},
		{Quiet: notifydomain.QuietHoursChange{End: &end}}}
	errs = make([]error, len(kinds))
	concurrently(len(kinds), func(i int) { _, errs[i] = n.ChangeSettings(ctx, owner, kinds[i]) })
	for _, err := range errs {
		must(t, err)
	}
	want := notifydomain.DefaultPreferences()
	want.Question, want.Publish, want.Quiet.On, want.Quiet.End = false, false, true, end
	if got, err := n.Settings(ctx, owner); err != nil || got != want {
		t.Fatalf("notification settings = %+v, %v, want %+v", got, err, want)
	}
}
