package account

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The daily update check (docs/update-check.md) asks the project once a day
// which version is the newest. The request carries a random id of this
// server, so the project can count installations, and nothing about the
// server or its people.

// UpdateCheckDefaultOn is what a server does that nobody has switched. True:
// it asks, the first time after a whole day with a switch that works, so that
// every admin can say no before. False: it sends nothing until an admin says
// yes in Admin → Server. internal/app/updatecheck_texts_test.go lists the
// texts that say which.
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

const updateCheckDoc = "https://github.com/mutex-solutions/cadenza/blob/main/docs/update-check.md"

// updateAskWithin bounds a request, from before it is claimed to its answer.
// Another server that is switched off waits a little longer than that.
const updateAskWithin, updateOtherWithin = 10 * time.Second, 11 * time.Second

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
	// FirstAt is the earliest time of the first request since the check was
	// switched on or came to this database, in Unix milliseconds. It moves on
	// while the server is not running. 0 once that request left, and while the
	// check is not on.
	FirstAt int64
	// LastAt is the last try in Unix milliseconds, 0 when there was none. It is
	// stored before the request leaves, so it proves no delivery.
	LastAt int64
	// LastResult is "ok", what went wrong, or "" when no answer is stored:
	// the request is on its way, or the server stopped during it.
	LastResult string
	// Latest is the newest version the project named, possibly this one.
	Latest string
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

// PrepareUpdateCheck ends the schedule when the environment or the build
// keeps the check from asking, so that a later start with it on waits a whole
// day. Call it before the server listens: a server that can't store this must
// not start, because the next one could not know that the check was off.
func (s *Service) PrepareUpdateCheck(ctx context.Context) error {
	if s.fixedUpdateCheck() == "" {
		return nil
	}
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	return s.d.Store.InTx(ctx, func(r Repo) error { return s.endUpdateSchedule(ctx, r) })
}

// RunUpdateCheck asks once a day until ctx ends. Start it once the server
// listens: the first day counts from there.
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

// lookForUpdate counts the first day and sends the request if it is due. It
// is false when there is nothing to look for again: turned off by the
// environment, without a key or in log mode.
func (s *Service) lookForUpdate(ctx context.Context, log *slog.Logger) bool {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	switch s.fixedUpdateCheck() {
	case "":
		s.updateFailure(ctx, log, s.askWhenDue(ctx, log))
		return true
	case UpdateCheckLog:
		err := s.previewUpdateCheck(ctx, log)
		s.updateFailure(ctx, log, err)
		return err != nil
	}
	return false
}

// updateFailure logs a database that does not answer once, not at every look.
func (s *Service) updateFailure(ctx context.Context, log *slog.Logger, err error) {
	if err != nil && ctx.Err() == nil && !s.updateFailed {
		log.Warn("update check: the database did not answer", "error", err)
	}
	s.updateFailed = err != nil
}

// previewUpdateCheck writes an example of the request to the log, with this
// server's id if it has one. It is a warning so that CADENZA_LOG_LEVEL=warn
// shows it, too.
func (s *Service) previewUpdateCheck(ctx context.Context, log *slog.Logger) error {
	st, err := readUpdateState(ctx, s.d.Store)
	if err != nil {
		return err
	}
	if st.ID == "" {
		st.ID = exampleInstallID
	}
	log.Warn("update check in log mode: this is an example of the request, it is not sent",
		"request", strings.Join(s.d.Updates.Request(st.ID, s.Mode()), "; "))
	return nil
}

// askWhenDue looks once. The request leaves only after a transaction stored
// it, which read the switch and which a server that lost its database can't
// commit. updateMu is held until the answer is stored, so that a switch in
// this process waits; the stored sender makes one in another process wait.
func (s *Service) askWhenDue(ctx context.Context, log *slog.Logger) error {
	within, cancel := context.WithTimeout(ctx, updateAskWithin)
	defer cancel()
	defer s.updateAsking.Store(false)
	var c updateClaim
	place, err := s.d.Place(within)
	if err == nil {
		ran := s.updateRan()
		err = s.d.Store.InTx(within, func(r Repo) (err error) {
			c, err = s.claimUpdateCheck(within, r, place, ran)
			s.updateAsking.Store(c.due) // from before anybody can read the claim
			return err
		})
	}
	s.updateCounting = err == nil && c.on // a look that failed showed no working switch
	if err != nil {
		return err
	}
	if c.armed {
		log.Info("in a day this server begins to ask the Cadenza project for the newest version once a day, and the project counts servers by it; "+
			"turn it off in Admin → Server or with CADENZA_UPDATE_CHECK=off", "first_request", time.UnixMilli(c.first).UTC(), "what_is_sent", updateCheckDoc)
	}
	if !c.due || within.Err() != nil {
		return nil
	}
	result, latest := s.d.Updates.Ask(within, c.st.ID, s.Mode())
	if ctx.Err() != nil {
		return nil // the server is stopping
	}
	if result != "ok" && result != c.before {
		log.Info("update check: no version, the next try is in a day", "result", result)
	}
	return s.d.Store.InTx(ctx, func(r Repo) error { return s.storeUpdateAnswer(ctx, r, c.st, result, latest) })
}

// UpdateCheck describes the update check for Admin → Server.
func (s *Service) UpdateCheck(ctx context.Context) (UpdateCheck, error) {
	out := UpdateCheck{State: s.fixedUpdateCheck()}
	if out.State == UpdateCheckEnvOff || out.State == UpdateCheckNoKey {
		return out, nil
	}
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		st, err := readUpdateState(ctx, r)
		if err != nil {
			return err
		}
		if out.State != UpdateCheckLog {
			if out.State, err = s.updateCheckSwitch(ctx, r); err != nil {
				return err
			}
		}
		w, err := readUpdateWait(ctx, r)
		if err != nil {
			return err
		}
		if out.State == UpdateCheckOff && s.updateUnderWay(w) {
			out.State = UpdateCheckOn // it is off once that request is over
		}
		if out.State == UpdateCheckOn {
			out.FirstAt = w.first()
		}
		if st.ID != "" {
			out.Request = s.d.Updates.Request(st.ID, s.Mode())
		}
		out.LastAt, out.LastResult, out.Latest = st.LastAt, st.LastResult, st.Latest
		return nil
	})
	return out, err
}

// SetUpdateCheck switches the update check. The environment and a build
// without a key win. Once it returns off, no request of any server on this
// database leaves: it waits for one on its way.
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
	place, err := s.d.Place(ctx)
	if err != nil {
		return err
	}
	changed, sending := false, false
	err = s.d.Store.InTx(ctx, func(r Repo) (err error) {
		if _, err := actingAdmin(ctx, r, actor); err != nil {
			return err
		}
		changed, sending, err = s.storeUpdateSwitch(ctx, r, actor, on, place)
		return err
	})
	if err != nil {
		return err
	}
	if changed {
		s.updateRan() // the day counts from here
		s.updateCounting = on
	}
	if !sending {
		return nil
	}
	// The server that had the database before this one may still be sending. It
	// claimed the request before this one started, so the time since counts.
	if left := updateOtherWithin - s.running(); left > 0 {
		if err := s.updatePause(ctx, left); err != nil {
			return err
		}
	}
	return s.d.Store.InTx(ctx, func(r Repo) error { return s.endUpdateSchedule(ctx, r) })
}
