package e2e

import (
	"testing"
)

// A device approved by its code renames, removes and ends sessions only on the
// computers it paired; a sign-in of the person themself does it on all of them.
func TestCodeDeviceChangesOnlyComputersItPaired(t *testing.T) {
	for _, mode := range []string{"local", "public"} {
		t.Run(mode, func(t *testing.T) {
			onEachDB(t, nil, func(t *testing.T, s *system) {
				s.must(s.owner, "POST", "/api/v1/server/mode", obj{"mode": mode})
				testCodeDeviceComputers(t, s, mode)
			})
		})
	}
}

func testCodeDeviceComputers(t *testing.T, s *system, mode string) {
	phoneID, phone := s.deviceByCode(s.owner, "Phone")
	_, tablet := s.deviceByCode(phone, "Tablet")
	desk := s.pairedBy(s.owner, "desk")
	travel := s.pairedBy(phone, "travel")
	fix := map[string]string{"local": "do it from the server's own computer",
		"public": "sign in here with a passkey or an emailed code, or do it from another device"}[mode]

	// Neither the owner's computer, nor for the tablet the one the phone paired.
	for name, try := range map[string]struct {
		token string
		on    computer
	}{"phone on the owner's": {phone, desk}, "tablet on the owner's": {tablet, desk}, "tablet on the phone's": {tablet, travel}} {
		for what, call := range map[string][3]any{
			"rename": {"POST", "/api/v1/machines/" + try.on.id + "/rename", obj{"name": "mine now"}},
			"remove": {"DELETE", "/api/v1/machines/" + try.on.id, nil},
			"end":    {"DELETE", "/api/v1/sessions/" + try.on.agent.id, nil},
		} {
			code, out := s.do(try.token, call[0].(string), call[1].(string), call[2])
			if e, _ := out["error"].(map[string]any); code != 403 || e["fix"] != fix {
				t.Errorf("%s, %s: got %d %v, want 403 with the fix %q", name, what, code, out, fix)
			}
		}
	}
	s.works(desk)
	s.works(travel)

	// The lists say it before anybody presses.
	s.offers(phone, map[string]bool{"desk": false, "travel": true})
	s.offers(tablet, map[string]bool{"desk": false, "travel": false})
	s.offers(s.owner, map[string]bool{"desk": true, "travel": true})

	// Its own: all three.
	s.must(phone, "POST", "/api/v1/machines/"+travel.id+"/rename", obj{"name": "train"})
	s.must(phone, "DELETE", "/api/v1/sessions/"+travel.agent.id, nil)
	s.ended("the session the phone ended", travel.agent.key)
	s.must(phone, "DELETE", "/api/v1/machines/"+travel.id, nil)
	s.ended("the computer the phone removed", travel.key)

	// A program ends its own session, whoever paired its computer.
	own := s.agentOn(desk.key, "ends-itself")
	s.must(own.key, "DELETE", "/api/v1/session", nil)
	s.ended("the session that ended itself", own.key)
	s.works(desk)

	// Its approver gone, a computer belongs to no other device approved by code.
	left := s.pairedBy(phone, "left behind")
	_, second := s.deviceByCode(s.owner, "Second phone")
	s.must(s.owner, "DELETE", map[string]string{"local": "/api/v1/trusted-devices/", "public": "/api/v1/auth/devices/"}[mode]+phoneID, nil)
	s.ended("the phone", phone)
	s.works(left)
	code, out := s.do(second, "DELETE", "/api/v1/machines/"+left.id, nil)
	s.refused("a computer whose approver is gone", code, out, 403)

	// The person's own sign-in: everything.
	for _, c := range []computer{desk, left} {
		s.must(s.owner, "POST", "/api/v1/machines/"+c.id+"/rename", obj{"name": "renamed " + c.id})
		s.must(s.owner, "DELETE", "/api/v1/sessions/"+c.agent.id, nil)
		s.must(s.owner, "DELETE", "/api/v1/machines/"+c.id, nil)
		s.ended("a computer the owner removed", c.key)
	}
}

// computer is a paired one with a session on it.
type computer struct {
	id, key string
	agent   agent
}

// pairedBy pairs a computer with the code typed in on by's device.
func (s *system) pairedBy(by, name string) computer {
	s.t.Helper()
	start := s.must("", "POST", "/api/v1/pair", obj{"hostname": name})
	s.must(by, "POST", "/api/v1/pair/approve", obj{"code": start["code"], "name": name})
	poll := s.must("", "POST", "/api/v1/pair/"+start["pair_id"].(string)+"/poll", obj{"secret": start["secret"]})
	c := computer{id: poll["machine_id"].(string), key: poll["machine_key"].(string)}
	c.agent = s.agentOn(c.key, "on "+name)
	return c
}

// deviceByCode connects a phone whose code by approves.
func (s *system) deviceByCode(by, name string) (id, token string) {
	s.t.Helper()
	ask := s.must("", "POST", "/api/v1/trusted-devices/requests", obj{"name": name, "kind": "phone"})
	s.must(by, "POST", "/api/v1/trusted-devices/approve", obj{"code": ask["code"]})
	poll := s.must("", "POST", "/api/v1/trusted-devices/requests/"+ask["request_id"].(string)+"/poll", obj{"secret": ask["secret"]})
	return poll["device_id"].(string), poll["token"].(string)
}

// works checks that a computer's key and its session's still do.
func (s *system) works(c computer) {
	s.t.Helper()
	s.must(c.key, "POST", "/api/v1/sessions", obj{"agent": "codex", "agent_session_id": "still " + c.id})
	s.must(c.agent.key, "GET", "/api/v1/session/usage", nil)
}

func (s *system) ended(what, token string) {
	s.t.Helper()
	code, out := s.do(token, "GET", "/api/v1/session/usage", nil)
	s.refused(what, code, out, 401)
}

// offers checks which computers, by name, and sessions on them the lists let
// token's device change.
func (s *system) offers(token string, want map[string]bool) {
	s.t.Helper()
	machines, _ := s.must(token, "GET", "/api/v1/machines", nil)["machines"].([]any)
	sessions, _ := s.must(token, "GET", "/api/v1/sessions", nil)["sessions"].([]any)
	for list, rows := range map[string][]any{"name": machines, "machine": sessions} {
		seen := map[string]bool{}
		for _, r := range rows {
			row := r.(map[string]any)
			name := row[list].(string)
			seen[name] = true
			if refused, _ := row["end_refused"].(bool); refused == want[name] {
				s.t.Errorf("%s: end_refused %v in %v", name, refused, row)
			}
		}
		if len(seen) != len(want) {
			s.t.Errorf("listed %v, want %v", seen, want)
		}
	}
}
