package storetest

import (
	"context"
	"encoding/json"
	"reflect"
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
		"WrappedSecrets":       testWrappedSecrets,
		"OneSetting":           testOneSetting,
		"OldPairings":          testOldPairings,
		"UnusedSessions":       testUnusedSessions,
		"ReportsMove":          testReportsMove,
		"OwnerPasskeysRemoved": testOwnerPasskeysRemoved,
		"SignOutElsewhere":     testSignOutElsewhere,
		"EmailOwnersWays":      testEmailOwnerKeepsAWayIn,
		"PasswordOwnersWays":   testPasswordOwnerKeepsAWayIn,
		"LastWaysAtOnce":       testLastWaysAtOnce,
		"LastPasskeyStays":     testLastPasskeyStays,
	}
}

func testOneSetting(t *testing.T, s Store) {
	t.Helper()
	clock, on, off := kernel.NewFakeClock(t0), true, false
	sg := access.NewSignin(access.SigninDeps{Store: s.Access(), Clock: clock, Pub: eventlog.NewBus(0)})
	must(t, access.NewService(s.Access(), clock, eventlog.NewBus(0)).Setup(ctx, "correct horse battery"))
	o, err := s.Access().GetOwner(ctx)
	must(t, err)
	admin := &accessdomain.Principal{Owner: o.ID, Role: accessdomain.RoleOwner}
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
	testOneSSOSetting(t, s, sg, admin)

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

	// The number of the choice is stored too: "Everything" that arrives after
	// "No names" is refused, also by a server that started again since.
	nothing, everything := notifydomain.ShowsNothing, notifydomain.ShowsEverything
	_, err = n.ChangeSettings(ctx, owner, notifydomain.PreferencesChange{Shows: &nothing, ShowsRev: &want.ShowsRev})
	must(t, err)
	n = notify.NewService(notify.Deps{Repo: s.Notify(), Clock: clock})
	got, err := n.ChangeSettings(ctx, owner, notifydomain.PreferencesChange{Shows: &everything, ShowsRev: &want.ShowsRev})
	if !kernel.HasReason(err, kernel.ReasonStale) || got.Shows != nothing || got.ShowsRev != want.ShowsRev+1 {
		t.Fatalf("a late choice to show more: %+v, %v", got, err)
	}
}

// testOneSSOSetting: admins changing different parts of company SSO at the same
// moment all get their way, and the client secret stays.
func testOneSSOSetting(t *testing.T, s Store, sg *access.Signin, admin *accessdomain.Principal) {
	t.Helper()
	_, err := sg.ChangeSettings(ctx, admin, access.SigninSettingsChange{SSO: &access.SSOSettingsView{On: true, Name: "Acme",
		Issuer: "https://id.acme.dev", ClientID: "c", ClientSecret: "s3cret", Domains: []string{"acme.dev", "acme.com"}, Group: "staff"}})
	must(t, err)
	name, domains, group, admins := "Acme SSO", []string{"acme.com"}, "", "admins"
	parts := []access.SSOSettingsChange{{Name: &name}, {Domains: &domains}, {Group: &group}, {AdminGroup: &admins}}
	errs := make([]error, len(parts))
	concurrently(len(parts), func(i int) {
		_, errs[i] = sg.ChangeSettings(ctx, admin, access.SigninSettingsChange{SSOChange: &parts[i]})
	})
	for _, err := range errs {
		must(t, err)
	}
	raw, err := s.Access().SigninSettings(ctx)
	must(t, err)
	var stored access.Settings
	must(t, json.Unmarshal(raw, &stored))
	want := access.SSOSettings{On: true, Name: name, Issuer: "https://id.acme.dev", ClientID: "c", Secret: "s3cret", Domains: domains, AdminGroup: admins}
	if !reflect.DeepEqual(stored.SSO, want) {
		t.Fatalf("company SSO = %+v, want %+v", stored.SSO, want)
	}
}

func testWrappedSecrets(t *testing.T, s Store) {
	keys, ok := s.(interface {
		ConfigureSecrets(context.Context, []byte, []byte, map[string]string) error
	})
	if !ok {
		t.Fatal("store cannot wrap secrets")
	}
	key := make([]byte, 32)
	must(t, keys.ConfigureSecrets(ctx, nil, key, nil))
	testPairings(t, s.Access())
	testDeviceRequests(t, s.Access())
	testDeviceCodes(t, s.Access())
	testShareHosts(t, s)
	testNotify(t, s)
	testSteps(t, s.Access())
	testSSOAndLog(t, s.Access())
	testHeldAfterDeletion(t, s)
	next := make([]byte, 32)
	next[0] = 1
	last := s.LastWrite()
	must(t, keys.ConfigureSecrets(ctx, key, next, nil))
	if !s.LastWrite().After(last) {
		t.Error("rewrapping secrets did not count as a write")
	}
	last = s.LastWrite()
	if err := keys.ConfigureSecrets(ctx, key, key, nil); err == nil {
		t.Fatal("previous key still accepted")
	}
	must(t, keys.ConfigureSecrets(ctx, next, next, nil))
	if !s.LastWrite().Equal(last) {
		t.Error("checking secrets counted as a write")
	}
	const name = "handle_hash_key"
	before, err := s.Settings().GetSetting(ctx, name)
	must(t, err)
	if err := keys.ConfigureSecrets(ctx, next, next, map[string]string{name: kernel.NewSecret("")}); !kernel.Is(err, kernel.KindConflict) {
		t.Errorf("expected renewal to refuse while names are held, got %v", err)
	}
	after, err := s.Settings().GetSetting(ctx, name)
	must(t, err)
	if after != before {
		t.Error("renewal changed the key protecting former names")
	}
	for _, handle := range []string{"ana.new", "ana.old", "ana.bad"} {
		held, err := s.Sharing().OldHandlesLike(ctx, handle)
		must(t, err)
		if len(held) != 1 || !held[0].Held(at) {
			t.Errorf("renewal lost hold on %s", handle)
		}
	}
}
