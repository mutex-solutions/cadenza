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

// Modes of CADENZA_UPDATE_CHECK (Config.UpdateCheck).
const (
	UpdateCheckOn  = "on"
	UpdateCheckOff = "off"
	UpdateCheckLog = "log" // writes the request to the log and sends nothing
)

// The other states of UpdateCheck: with on, off and log, all it can be in.
// Only on and off can be switched in the web app.
const (
	UpdateCheckEnvOff = "env_off" // the environment turned it off
	UpdateCheckNoKey  = "no_key"  // this build can't sign the request
)

const (
	settingUpdateCheck = "update_check"
	// settingUpdateCheckOff is the switch, apart from the state, so that
	// storing an answer can never undo it.
	settingUpdateCheckOff = "update_check_off"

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

// RunUpdateCheck asks once a day until ctx ends, the first time when the
// server first starts.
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
// at once.
func (s *Service) startUpdateCheck(ctx context.Context) (updateState, error) {
	st, err := s.updateCheckState(ctx)
	if err != nil || st.ID != "" {
		return st, err
	}
	st.ID = newInstallID()
	return st, s.saveUpdateCheck(ctx, st)
}

// checkForUpdate sends the request when it is due. updateMu is held for the
// whole request: the switch waits for one on its way, and once it is off none
// leaves. A lock in memory is enough, because one process at a time writes to
// a database (the writer claim): another replica waits before it gets here.
func (s *Service) checkForUpdate(ctx context.Context, log *slog.Logger) {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	st, before, due, err := s.claimUpdateCheck(ctx)
	if err != nil && ctx.Err() == nil {
		log.Warn("update check: the database did not answer", "error", err)
	}
	if err != nil || !due {
		return
	}
	if before == "" {
		log.Info("this server asks the Cadenza project for the newest version once a day, and the project counts servers by it; "+
			"turn it off in Admin → Server or with CADENZA_UPDATE_CHECK=off", "what_is_sent", updateCheckDoc)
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
func (s *Service) claimUpdateCheck(ctx context.Context) (st updateState, before string, due bool, err error) {
	off, err := s.updateCheckSwitchedOff(ctx)
	if err != nil || off {
		return st, "", false, err
	}
	if st, err = s.startUpdateCheck(ctx); err != nil {
		return st, "", false, err
	}
	now, latest := s.d.Clock.Now(), updateCheckEvery+updateCheckJitter
	// A time further away than that was stored while the clock was wrong.
	if next := time.UnixMilli(st.NextAt); now.Before(next) && !next.After(now.Add(latest)) {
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
		off, err := s.updateCheckSwitchedOff(ctx)
		if err != nil {
			return UpdateCheck{}, err
		}
		out.State = UpdateCheckOn
		if off {
			out.State = UpdateCheckOff
		}
	}
	if st.ID != "" {
		out.Request = s.d.Updates.Request(st.ID, s.Mode())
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
	off, err := s.updateCheckSwitchedOff(ctx)
	if err != nil || off != on {
		return err // or it already is as asked
	}
	stored, detail := "1", UpdateCheckOff
	if on {
		stored, detail = "", UpdateCheckOn
	}
	if err := s.d.Settings.SetSetting(ctx, settingUpdateCheckOff, stored); err != nil {
		return err
	}
	return s.d.Store.InTx(ctx, func(r Repo) error { return s.log(ctx, r, actor, "update-check", "", detail) })
}

func (s *Service) updateCheckSwitchedOff(ctx context.Context) (bool, error) {
	v, err := s.d.Settings.GetSetting(ctx, settingUpdateCheckOff)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return v != "", err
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
