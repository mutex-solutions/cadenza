package storetest

import (
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

const strangerWithApp kernel.OwnerID = "o_other"

// appKeyTests end the sign-in an app was handed from. What the app gave ends
// with it, unless the app itself asked to be the only one that stays.
func appKeyTests() map[string]func(*testing.T, Store) {
	tests := make(map[string]func(*testing.T, Store))
	for _, tc := range []struct {
		name  string
		end   func(*testing.T, access.Store, *access.Signin)
		ended []string
	}{
		{"OwnSignOut", endAs("d_root", "d_root"), []string{"d_app"}},
		{"EndedByAnother", endAs("d_other", "d_root"), []string{"d_app"}},
		{"EndedByItsApp", endAs("d_app", "d_root"), nil},
		{"LocalSignOut", func(t *testing.T, a access.Store, _ *access.Signin) {
			must(t, a.InTx(ctx, func(r access.Repo) error { return r.DeleteWebSession(ctx, "fixture_dv_leaf", t0) }))
		}, []string{"d_local_app"}},
		{"LocalReset", func(t *testing.T, a access.Store, _ *access.Signin) {
			must(t, a.InTx(ctx, func(r access.Repo) error { return r.DeleteOwnerWebSessions(ctx, owner, t0) }))
		}, []string{"d_local_app"}},
		{"TrustedDeviceRemoved", func(t *testing.T, a access.Store, _ *access.Signin) {
			svc := access.NewService(a, kernel.NewFakeClock(t0), eventlog.NewBus(0))
			must(t, svc.RemoveDevice(ctx, &accessdomain.Principal{Owner: owner}, "dv_leaf"))
		}, []string{"d_local_app"}},
		{"ElsewhereFromTheApp", endOthersAs("d_app"), []string{"d_local_app", "d_lone"}},
		{"ElsewhereFromTheLocalApp", func(t *testing.T, _ access.Store, sg *access.Signin) {
			wantEndRefused(t, sg.EndOtherDevices(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_local_app"}))
		}, nil},
		{"ElsewhereFromAnother", endOthersAs("d_other"), []string{"d_app", "d_local_app", "d_lone"}},
	} {
		tests["AppKeys"+tc.name] = func(t *testing.T, s Store) {
			a := s.Access()
			sg := deviceTree(t, a)
			addLocalDevices(t, a, map[string]string{"dv_leaf": ""})
			must(t, a.CreateWebSession(ctx, &accessdomain.WebSession{Owner: owner, DeviceID: "dv_leaf", TokenHash: "fixture_" + "dv_leaf", CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)}))
			addApp(t, a, owner, "d_app", "d_root")
			addApp(t, a, owner, "d_local_app", accessdomain.ParentWebSession+"fixture_dv_leaf")
			addApp(t, a, owner, "d_lone", "")
			addApp(t, a, strangerWithApp, "d_theirs", "d_root")
			keys := s.(KeyStore).Keys()
			mine := []string{"d_app", "d_local_app", "d_lone"}
			for _, id := range mine {
				addDeviceAnswers(t, keys, owner, id, id)
			}
			addDeviceAnswers(t, keys, strangerWithApp, "d_theirs", "d_theirs")

			tc.end(t, a, sg)
			for _, id := range mine {
				checkDeviceAnswers(t, keys, owner, id, slices.Contains(tc.ended, id))
			}
			checkDeviceAnswers(t, keys, strangerWithApp, "d_theirs", false)
		}
	}
	return tests
}

func addApp(t *testing.T, a access.Store, account kernel.OwnerID, id, parent string) {
	t.Helper()
	must(t, a.CreateSigninDevice(ctx, &accessdomain.Device{ID: id, Account: account, Kind: accessdomain.DeviceApp, TokenHash: "fixture_" + id, Parent: parent,
		CreatedAt: t0, LastUsedAt: t0, ExpiresAt: t0.Add(time.Hour)}))
}

// endAs signs a device out from the device by.
func endAs(by, id string) func(*testing.T, access.Store, *access.Signin) {
	return func(t *testing.T, _ access.Store, sg *access.Signin) {
		must(t, sg.EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: by}, id))
	}
}

// endOthersAs signs out everywhere but on the device by.
func endOthersAs(by string) func(*testing.T, access.Store, *access.Signin) {
	return func(t *testing.T, _ access.Store, sg *access.Signin) {
		must(t, sg.EndOtherDevices(ctx, &accessdomain.Principal{Owner: owner, DeviceID: by}))
	}
}
