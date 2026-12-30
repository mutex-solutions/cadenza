package storetest

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// Every device has both an answer awaiting pickup and one in use.
func deviceKeyTests() map[string]func(*testing.T, Store) {
	tests := make(map[string]func(*testing.T, Store))
	for _, tc := range []struct {
		name  string
		ended []string
	}{
		{"Own", []string{"d_root"}},
		{"Another", []string{"d_root", "d_phone", "d_next", "dv_leaf"}},
		{"RemovedApprover", []string{"d_root", "d_phone", "d_next", "dv_leaf"}},
		{"KeepCaller", []string{"d_root", "dv_leaf"}},
		{"Admin", []string{"dv_leaf"}},
		{"Disable", []string{"d_root", "d_phone", "d_next", "d_other", "dv_leaf", "dv_keep"}},
		{"Elsewhere", []string{"d_root", "d_phone", "d_next", "dv_leaf", "dv_keep"}},
		{"ElsewhereLocal", []string{"d_root", "d_phone", "d_next", "d_other", "dv_leaf"}},
		{"LocalSignout", []string{"dv_leaf"}},
		{"LocalReset", []string{"dv_leaf", "dv_keep"}},
		{"Rollback", nil},
	} {
		tests["DeviceKeys"+tc.name] = func(t *testing.T, s Store) {
			a := s.Access()
			sg := deviceTree(t, a)
			addLocalDevices(t, a, map[string]string{"dv_leaf": "d_root", "dv_keep": ""})
			keys := s.(KeyStore).Keys()
			ids := []string{"d_root", "d_phone", "d_next", "d_other", "dv_leaf", "dv_keep"}
			for _, id := range ids {
				ref := id
				if id == "dv_leaf" || id == "dv_keep" {
					must(t, a.CreateWebSession(ctx, &accessdomain.WebSession{Owner: owner, DeviceID: id, TokenHash: "fixture_" + id, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)}))
					ref = accessdomain.ParentWebSession + "fixture_" + id
				}
				addDeviceAnswers(t, keys, owner, id, ref)
			}
			endForDeviceTest(t, a, sg, keys, tc.name)
			for _, id := range ids {
				checkDeviceAnswers(t, keys, owner, id, slices.Contains(tc.ended, id))
			}
		}
	}
	return tests
}

func endForDeviceTest(t *testing.T, a access.Store, sg *access.Signin, keys keyuse.Store, action string) {
	t.Helper()
	other := &accessdomain.Principal{Owner: owner, DeviceID: "d_other"}
	switch action {
	case "Own":
		must(t, sg.EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_root"}, "d_root"))
	case "Another":
		must(t, sg.EndDevice(ctx, other, "d_root"))
	case "RemovedApprover":
		must(t, sg.EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_phone"}, "d_phone"))
		checkDeviceAnswers(t, keys, owner, "d_next", false)
		must(t, sg.EndDevice(ctx, other, "d_root"))
	case "KeepCaller":
		must(t, sg.EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_phone"}, "d_root"))
	case "Admin":
		svc := access.NewService(a, kernel.NewFakeClock(t0), eventlog.NewBus(0))
		must(t, svc.RemoveDevice(ctx, &accessdomain.Principal{Owner: owner, Role: accessdomain.RoleAdmin}, "dv_leaf"))
	case "Disable":
		must(t, sg.EndAll(ctx, owner))
	case "Elsewhere":
		must(t, sg.EndOtherDevices(ctx, other))
	case "ElsewhereLocal":
		must(t, sg.EndOtherDevices(ctx, &accessdomain.Principal{Owner: owner, WebDevice: "dv_keep"}))
	case "LocalSignout":
		must(t, a.InTx(ctx, func(r access.Repo) error { return r.DeleteWebSession(ctx, "fixture_dv_leaf", t0) }))
	case "LocalReset":
		must(t, a.InTx(ctx, func(r access.Repo) error { return r.DeleteOwnerWebSessions(ctx, owner, t0) }))
	case "Rollback":
		rollBackDeviceEnds(t, a)
	default:
		t.Fatalf("unknown device action %s", action)
	}
}

func rollBackDeviceEnds(t *testing.T, a access.Store) {
	t.Helper()
	abort := errors.New("roll back")
	err := a.InTx(ctx, func(r access.Repo) error {
		if _, err := r.EndSigninDevice(ctx, owner, "d_root", t0); err != nil {
			return err
		}
		if err := r.RemoveTrustedDevice(ctx, owner, "dv_leaf", t0); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
}

func addDeviceAnswers(t *testing.T, keys keyuse.Store, account kernel.OwnerID, id, ref string) {
	t.Helper()
	must(t, keys.InTx(ctx, func(r keyuse.Repo) error {
		for _, state := range []keydomain.RequestState{keydomain.RequestLive, keydomain.RequestSent} {
			q := &keydomain.Request{ID: id + string(state), Owner: account, MachineID: "m_fixture", SessionID: "s_fixture", State: keydomain.RequestWaiting, AskedAt: t0, Deadline: t0.Add(time.Hour)}
			if err := r.AddKeyRequest(ctx, q); err != nil {
				return err
			}
			q.State, q.AnsweredBy, q.ExpiresAt = state, ref, t0.Add(time.Hour)
			if state == keydomain.RequestSent {
				q.Sealed = "marker"
			}
			if err := r.SaveKeyRequest(ctx, q); err != nil {
				return err
			}
		}
		return nil
	}))
}

func checkDeviceAnswers(t *testing.T, keys keyuse.Store, account kernel.OwnerID, id string, ended bool) {
	t.Helper()
	for _, state := range []keydomain.RequestState{keydomain.RequestLive, keydomain.RequestSent} {
		q, err := keys.KeyRequest(ctx, account, id+string(state))
		must(t, err)
		if ended {
			if q.Open() || q.Result != "stopped" || q.Sealed != "" || !q.ClosedAt.Equal(t0) {
				t.Errorf("%s: %s, want stopped at device end", q.ID, q.State)
			}
		} else if q.State != state || state == keydomain.RequestSent && q.Sealed != "marker" {
			t.Errorf("%s: %s, want unchanged", q.ID, q.State)
		}
	}
}
