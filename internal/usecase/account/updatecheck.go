package account

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The daily update check (docs/update-check.md) asks the project once a day
// which version is the newest. The request carries a random id of this
// server, so the project can count installations, and nothing about the
// server or its people.

// UpdateCheckDefaultOn is what a server does that nobody has switched. True:
// it asks, the first time a day after its id is made, so that every admin can
// say no before. False: it sends nothing until an admin says yes in Admin →
// Server. internal/app/updatecheck_texts_test.go lists the texts that say which.
const UpdateCheckDefaultOn = true

// Modes of CADENZA_UPDATE_CHECK (Config.UpdateCheck).
const (
	UpdateCheckOn  = "on"
	UpdateCheckOff = "off"
	UpdateCheckLog = "log" // writes the request to the log and sends nothing
)

// The other states of UpdateCheck: with on, off and log, all it can be in.
// Only on, off and ask can be switched in the web app.
const (
	UpdateCheckAsk    = "ask"     // off until an admin says yes or no
	UpdateCheckEnvOff = "env_off" // the environment turned it off
	UpdateCheckNoKey  = "no_key"  // this build can't sign the request
)

const (
	settingUpdateCheck = "update_check"
	// settingUpdateCheckOff is the switch, apart from the state, so that
	// storing an answer can never undo it. Empty is an admin's on, no row is
	// nobody's word yet.
	settingUpdateCheckOff = "update_check_off"

	// updateCheckEvery is also how long the first request waits.
	updateCheckEvery  = 24 * time.Hour
	updateCheckJitter = 30 * time.Minute
	// updateCheckPoll is how often the server looks whether the daily request
	// is due.
	updateCheckPoll = 10 * time.Minute
	updateCheckDoc  = "https://github.com/mutex-solutions/cadenza/blob/main/docs/update-check.md"
)

// Updates asks the project for the newest version.
type Updates interface {
	// Ask sends the request once, within seconds. The result is "ok" or what
	// went wrong; latest is a plain X.Y.Z, or "" when it is not known.
	Ask(ctx context.Context, id, mode string) (result, latest string)
	// Request is the request Ask would send now, a line per part.
	Request(id, mode string) []string
}

// UpdateCheck is the daily update check as admins see it.
type UpdateCheck struct {
	State string
	// Request is what this server sends, with its id; none when the check can't
	// be switched on here.
	Request []string
	// FirstAt is when the first request is due, in Unix milliseconds; 0 once
	// it left, and while the check is not on.
	FirstAt int64
	LastAt  int64 // Unix milliseconds; 0 when it never asked
	// LastResult is "ok", what went wrong, or "" while a request is on its way.
	LastResult string
	// Latest is the newest version the project named, possibly this one.
	Latest string
}

// updateState is what the settings table keeps of the check. The id is made
// once and never again: a new one would count this server twice.
type updateState struct {
	ID         string `json:"id"`
	NextAt     int64  `json:"next_at"`
	LastAt     int64  `json:"last_at,omitempty"`
	LastResult string `json:"last_result,omitempty"`
	Latest     string `json:"latest,omitempty"`
}

// fixedUpdateCheck is the state the environment or the build sets; "" when
// the stored switch decides.
func (s *Service) fixedUpdateCheck() string {
	switch {
	case s.d.Config.UpdateCheck != UpdateCheckOn && s.d.Config.UpdateCheck != UpdateCheckLog:
		return UpdateCheckEnvOff
	case s.d.Updates == nil:
		return UpdateCheckNoKey
	case s.d.Config.UpdateCheck == UpdateCheckLog:
		return UpdateCheckLog
	}
	return ""
}

// RunUpdateCheck asks once a day until ctx ends, the first time a day after
// the server first starts with the check on.
func (s *Service) RunUpdateCheck(ctx context.Context, log *slog.Logger) {
	t := time.NewTicker(updateCheckPoll)
	defer t.Stop()
	for s.lookForUpdate(ctx, log) {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// lookForUpdate sends the request if it is due. It is false when this server
// never sends one: turned off by its environment or without a key, when it
// has no id either, or in log mode.
func (s *Service) lookForUpdate(ctx context.Context, log *slog.Logger) bool {
	switch s.fixedUpdateCheck() {
	case UpdateCheckEnvOff, UpdateCheckNoKey:
		return false
	case UpdateCheckLog:
		if st, err := s.startUpdateCheck(ctx); err == nil {
			log.Info("update check in log mode: this is the request, it is not sent",
				"request", strings.Join(s.d.Updates.Request(st.ID, s.Mode()), "; "))
		}
		return false
	}
	s.checkForUpdate(ctx, log)
	return true
}

// startUpdateCheck reads the stored state; the first time it makes it, due
// in a day. The caller holds updateMu, or is alone.
func (s *Service) startUpdateCheck(ctx context.Context) (updateState, error) {
	st, err := s.updateCheckState(ctx)
	if err != nil || st.ID != "" {
		return st, err
	}
	st.ID, st.NextAt = newInstallID(), s.d.Clock.Now().Add(updateCheckEvery).UnixMilli()
	return st, s.saveUpdateCheck(ctx, st)
}

// checkForUpdate sends the request when it is due. updateMu is held for the
// whole request: the switch waits for one on its way, and once it is off none
// leaves. A lock in memory is enough, because one process at a time writes to
// a database (the writer claim): another replica waits before it gets here.
func (s *Service) checkForUpdate(ctx context.Context, log *slog.Logger) {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	st, before, due, err := s.claimUpdateCheck(ctx, log)
	if err != nil && ctx.Err() == nil && !s.updateFailed {
		log.Warn("update check: the database did not answer", "error", err) // once, not at every look
	}
	s.updateFailed = err != nil
	if err != nil || !due {
		return
	}
	result, latest := s.d.Updates.Ask(ctx, st.ID, s.Mode())
	if ctx.Err() != nil {
		return // the server is stopping
	}
	st.LastResult = result
	if latest != "" {
		st.Latest = latest
	}
	if err := s.saveUpdateCheck(ctx, st); err != nil {
		log.Warn("update check: the answer was not stored", "error", err)
	}
	if result != "ok" && result != before {
		log.Info("update check: no answer, the next try is in a day", "result", result)
	}
}

// claimUpdateCheck reports whether a request is due now, and what came of
// the one before. The next one's time is stored before this one leaves, so a
// crash, a failure or a server without internet costs a day and never a
// second request.
func (s *Service) claimUpdateCheck(ctx context.Context, log *slog.Logger) (st updateState, before string, due bool, err error) {
	state, err := s.updateCheckSwitch(ctx)
	if err != nil || state != UpdateCheckOn {
		return st, "", false, err
	}
	if st, err = s.updateCheckState(ctx); err != nil {
		return st, "", false, err
	}
	if st.ID == "" {
		if st, err = s.startUpdateCheck(ctx); err == nil {
			log.Info("from tomorrow on this server asks the Cadenza project for the newest version once a day, and the project counts servers by it; "+
				"turn it off in Admin → Server or with CADENZA_UPDATE_CHECK=off", "first_request", time.UnixMilli(st.NextAt).UTC(), "what_is_sent", updateCheckDoc)
		}
		return st, "", false, err
	}
	now, next := s.d.Clock.Now(), time.UnixMilli(st.NextAt)
	// A time further away than this was stored while the clock was wrong. The
	// first request waits its day again then.
	wrong := next.After(now.Add(updateCheckEvery + updateCheckJitter))
	if wrong && st.LastAt == 0 {
		st.NextAt = now.Add(updateCheckEvery).UnixMilli()
		return st, "", false, s.saveUpdateCheck(ctx, st)
	}
	if now.Before(next) && !wrong {
		return st, "", false, nil
	}
	before = st.LastResult
	st.LastAt, st.LastResult = now.UnixMilli(), ""
	st.NextAt = now.Add(updateCheckEvery + updateJitter()).UnixMilli()
	return st, before, true, s.saveUpdateCheck(ctx, st)
}

// UpdateCheck describes the update check for Admin → Server.
func (s *Service) UpdateCheck(ctx context.Context) (UpdateCheck, error) {
	out := UpdateCheck{State: s.fixedUpdateCheck()}
	if out.State == UpdateCheckEnvOff || out.State == UpdateCheckNoKey {
		return out, nil
	}
	st, err := s.updateCheckState(ctx)
	if err != nil {
		return UpdateCheck{}, err
	}
	if out.State == "" {
		if out.State, err = s.updateCheckSwitch(ctx); err != nil {
			return UpdateCheck{}, err
		}
	}
	if st.ID != "" {
		out.Request = s.d.Updates.Request(st.ID, s.Mode())
	}
	if out.State == UpdateCheckOn && st.LastAt == 0 {
		out.FirstAt = st.NextAt
	}
	out.LastAt, out.LastResult, out.Latest = st.LastAt, st.LastResult, st.Latest
	return out, nil
}

// SetUpdateCheck switches the update check. The environment and a build
// without a key win. It waits for a request on its way.
func (s *Service) SetUpdateCheck(ctx context.Context, actor kernel.OwnerID, on bool) (UpdateCheck, error) {
	switch s.fixedUpdateCheck() {
	case UpdateCheckNoKey:
		return UpdateCheck{}, kernel.Conflict("this build never asks for updates; only the project's releases do")
	case UpdateCheckEnvOff, UpdateCheckLog:
		return UpdateCheck{}, kernel.Conflict("the server's environment sets the update check").
			WithFix("change CADENZA_UPDATE_CHECK or DO_NOT_TRACK in the server's environment and restart it")
	}
	if err := s.switchUpdateCheck(ctx, actor, on); err != nil {
		return UpdateCheck{}, err
	}
	return s.UpdateCheck(ctx)
}

func (s *Service) switchUpdateCheck(ctx context.Context, actor kernel.OwnerID, on bool) error {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	stored, want := "1", UpdateCheckOff
	if on {
		stored, want = "", UpdateCheckOn
		// Made here and not at the next look, so that the answer names the day.
		if _, err := s.startUpdateCheck(ctx); err != nil {
			return err
		}
	}
	state, err := s.updateCheckSwitch(ctx)
	if err != nil || state == want {
		return err // or it already is as asked
	}
	if err := s.d.Settings.SetSetting(ctx, settingUpdateCheckOff, stored); err != nil {
		return err
	}
	return s.d.Store.InTx(ctx, func(r Repo) error { return s.log(ctx, r, actor, "update-check", "", want) })
}

// updateCheckSwitch is on, off or ask: what an admin chose, or what a server
// does before one did.
func (s *Service) updateCheckSwitch(ctx context.Context) (string, error) {
	v, err := s.d.Settings.GetSetting(ctx, settingUpdateCheckOff)
	switch {
	case kernel.Is(err, kernel.KindNotFound) && s.d.Config.UpdateCheckAsks:
		return UpdateCheckAsk, nil
	case err != nil && !kernel.Is(err, kernel.KindNotFound):
		return "", err
	case v != "":
		return UpdateCheckOff, nil
	}
	return UpdateCheckOn, nil
}

// updateCheckState is the stored state, the zero value when there is none.
func (s *Service) updateCheckState(ctx context.Context) (updateState, error) {
	var st updateState
	v, err := s.d.Settings.GetSetting(ctx, settingUpdateCheck)
	if kernel.Is(err, kernel.KindNotFound) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal([]byte(v), &st); err != nil {
		return st, kernel.Internal(err, "read the update check's state")
	}
	return st, nil
}

func (s *Service) saveUpdateCheck(ctx context.Context, st updateState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return kernel.Internal(err, "store the update check's state")
	}
	return s.d.Settings.SetSetting(ctx, settingUpdateCheck, string(b))
}

// newInstallID is a random UUID (version 4), made from nothing of the server.
func newInstallID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails (crypto/rand)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// updateJitter spreads the servers' requests over the day.
func updateJitter() time.Duration {
	n, _ := rand.Int(rand.Reader, big.NewInt(int64(updateCheckJitter))) // never fails (crypto/rand)
	return time.Duration(n.Int64())
}
