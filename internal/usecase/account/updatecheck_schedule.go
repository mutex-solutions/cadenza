package account

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// What the update check stores and when a request is due. Everything here
// runs inside one transaction of the caller, which holds updateMu.

const (
	settingUpdateCheck = "update_check"
	// settingUpdateCheckOff is the switch, apart from the rest, so that
	// storing an answer can never undo it. Empty is an admin's on, no row is
	// nobody's word yet.
	settingUpdateCheckOff = "update_check_off"
	// settingUpdateCheckWait is the schedule. A restore deletes it by this
	// name (sqlstore.UpdateCheckSchedule), and the server counts a new day.
	settingUpdateCheckWait = "update_check_wait"

	// updateCheckLock is taken like an account's lock before anything is
	// changed, so that a claim and the switch of two servers on one Postgres
	// database run one after the other, each reading what the other stored.
	updateCheckLock kernel.OwnerID = "update-check"

	// updateCheckEvery is also how long the first request waits.
	updateCheckEvery  = 24 * time.Hour
	updateCheckJitter = 30 * time.Minute
	// updateCheckPoll is how often the server looks whether the daily request
	// is due, and stores how long it has been running.
	updateCheckPoll = 10 * time.Minute

	// exampleInstallID stands for the id in an example without one.
	exampleInstallID = "00000000-0000-0000-0000-000000000000"
)

// updateState is what the settings table keeps of the check. The id is made
// once and never again: a new one would count this server twice.
type updateState struct {
	ID         string `json:"id"`
	LastAt     int64  `json:"last_at,omitempty"`
	LastResult string `json:"last_result,omitempty"`
	Latest     string `json:"latest,omitempty"`
}

// updateWait is the schedule. The first request waits until the server ran
// for a day and the clock says a day passed, whichever takes longer: a clock
// that is set right can't shorten it, nor can restarts.
type updateWait struct {
	// Place is the database the schedule was made in. In another place, such
	// as a copy of its file, the day starts again.
	Place   string `json:"place,omitempty"`
	ArmedAt int64  `json:"armed_at,omitempty"`
	Ran     int64  `json:"ran_ms,omitempty"` // counted running time of the first day
	SeenAt  int64  `json:"seen_at,omitempty"`
	// NextAt is the next request after the first.
	NextAt int64 `json:"next_at,omitempty"`
	// Sender is the process whose request may be on its way. Whatever else
	// changes, it stays until that request is over (updateUnderWay).
	Sender string `json:"sender,omitempty"`
}

// first is the earliest time of the first request, 0 once it left.
func (w updateWait) first() int64 {
	if w.ArmedAt == 0 || w.NextAt != 0 {
		return 0
	}
	day := updateCheckEvery.Milliseconds()
	return max(w.ArmedAt+day, w.SeenAt+day-w.Ran)
}

// updateUnderWay reports whether a request may still be on its way: one of
// this process, or one of a server that had the database before. That server
// claimed it before this one started, so it is over once this one has been
// running longer than a request takes.
func (s *Service) updateUnderWay(w updateWait) bool {
	switch w.Sender {
	case "":
		return false
	case s.updateSender:
		return s.updateAsking.Load()
	}
	return s.running() < updateOtherWithin
}

// endedUpdateWait is the schedule without its times: all that is left of w is
// a request that is under way.
func (s *Service) endedUpdateWait(w updateWait) updateWait {
	if s.updateUnderWay(w) {
		return updateWait{Sender: w.Sender}
	}
	return updateWait{}
}

// updateClaim is what one look found.
type updateClaim struct {
	on, armed, due bool
	first          int64
	st             updateState
	before         string // the result of the request before
}

// updateRan is the running time since it was last called, or 0 when that
// time doesn't count.
func (s *Service) updateRan() time.Duration {
	now, before := s.running(), s.updateMark
	s.updateMark = now
	if !s.updateCounting {
		return 0
	}
	return now - before
}

// claimUpdateCheck counts the first day and claims a request that is due.
// The next one's time is stored before this one leaves, so a crash, a
// failure or a server without internet costs a day and never a second
// request.
func (s *Service) claimUpdateCheck(ctx context.Context, r Repo, place string, ran time.Duration) (c updateClaim, err error) {
	if err := r.LockOwner(ctx, updateCheckLock); err != nil {
		return c, err
	}
	state, err := s.updateCheckSwitch(ctx, r)
	if err != nil {
		return c, err
	}
	if state != UpdateCheckOn {
		return c, nil
	}
	c.on = true
	w, err := readUpdateWait(ctx, r)
	if err != nil {
		return c, err
	}
	if c.st, err = readUpdateState(ctx, r); err != nil {
		return c, err
	}
	now := s.d.Clock.Now()
	if w.ArmedAt == 0 || w.Place != place {
		c.armed = true
		c.first, err = s.armUpdateCheck(ctx, r, w, place)
		return c, err
	}
	if !w.due(now, ran) || s.updateUnderWay(w) {
		return c, saveUpdateRow(ctx, r, settingUpdateCheckWait, w)
	}
	c.due, c.before = true, c.st.LastResult
	c.st.LastAt, c.st.LastResult = now.UnixMilli(), ""
	w.NextAt, w.Sender = now.Add(updateCheckEvery+updateJitter()).UnixMilli(), s.updateSender
	if err := saveUpdateRow(ctx, r, settingUpdateCheck, c.st); err != nil {
		return c, err
	}
	return c, saveUpdateRow(ctx, r, settingUpdateCheckWait, w)
}

// due counts ran and reports whether a request is due at now. A clock that
// went back postpones it.
func (w *updateWait) due(now time.Time, ran time.Duration) bool {
	at, day := now.UnixMilli(), updateCheckEvery.Milliseconds()
	w.SeenAt = at
	if w.NextAt == 0 {
		w.ArmedAt = min(w.ArmedAt, at)
		w.Ran += ran.Milliseconds()
		return w.Ran >= day && at-w.ArmedAt >= day
	}
	if w.NextAt > at+day+updateCheckJitter.Milliseconds() {
		w.NextAt = at + day
	}
	return at >= w.NextAt
}

// armUpdateCheck starts the first day, and makes the id if there is none. It
// returns the earliest time of the first request. was is the schedule before.
func (s *Service) armUpdateCheck(ctx context.Context, r Repo, was updateWait, place string) (int64, error) {
	st, err := readUpdateState(ctx, r)
	if err != nil {
		return 0, err
	}
	if st.ID == "" {
		st.ID = newInstallID()
		if err := saveUpdateRow(ctx, r, settingUpdateCheck, st); err != nil {
			return 0, err
		}
	}
	now := s.d.Clock.Now().UnixMilli()
	w := s.endedUpdateWait(was)
	w.Place, w.ArmedAt, w.SeenAt = place, now, now
	return w.first(), saveUpdateRow(ctx, r, settingUpdateCheckWait, w)
}

// storeUpdateAnswer keeps what came of st's request, unless another one was
// claimed since. A good answer replaces the newest version also when it
// names none: the project took one back.
func (s *Service) storeUpdateAnswer(ctx context.Context, r Repo, asked updateState, result, latest string) error {
	if err := r.LockOwner(ctx, updateCheckLock); err != nil {
		return err
	}
	st, err := readUpdateState(ctx, r)
	if err != nil || st.ID != asked.ID || st.LastAt != asked.LastAt {
		return err
	}
	st.LastResult = result
	if result == "ok" {
		st.Latest = latest
	}
	if err := saveUpdateRow(ctx, r, settingUpdateCheck, st); err != nil {
		return err
	}
	w, err := readUpdateWait(ctx, r)
	if err != nil || w.Sender != s.updateSender {
		return err
	}
	w.Sender = ""
	return saveUpdateRow(ctx, r, settingUpdateCheckWait, w)
}

// storeUpdateSwitch stores the switch, its schedule and the admins' log.
// sending is true when it is off while another process may still be sending.
func (s *Service) storeUpdateSwitch(ctx context.Context, r Repo, actor kernel.OwnerID, on bool, place string) (changed, sending bool, err error) {
	if err := r.LockOwner(ctx, updateCheckLock); err != nil {
		return false, false, err
	}
	stored, want := "1", UpdateCheckOff
	if on {
		stored, want = "", UpdateCheckOn
	}
	w, err := readUpdateWait(ctx, r)
	if err != nil {
		return false, false, err
	}
	sending = !on && s.updateUnderWay(w)
	state, err := s.updateCheckSwitch(ctx, r)
	if err != nil || state == want {
		return false, sending, err
	}
	if err := r.SetSetting(ctx, settingUpdateCheckOff, stored); err != nil {
		return false, false, err
	}
	if on {
		_, err = s.armUpdateCheck(ctx, r, w, place)
	} else {
		err = saveUpdateRow(ctx, r, settingUpdateCheckWait, s.endedUpdateWait(w))
	}
	if err != nil {
		return false, false, err
	}
	return true, sending, s.log(ctx, r, actor, "update-check", "", want)
}

// updateCheckSwitch is on, off or ask: what an admin chose, or what a server
// does before one did.
func (s *Service) updateCheckSwitch(ctx context.Context, r Repo) (string, error) {
	v, err := r.GetSetting(ctx, settingUpdateCheckOff)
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

// endUpdateSchedule ends the schedule: the next time the check is on, its
// day starts again.
func (s *Service) endUpdateSchedule(ctx context.Context, r Repo) error {
	if err := r.LockOwner(ctx, updateCheckLock); err != nil {
		return err
	}
	w, err := readUpdateWait(ctx, r)
	ended := s.endedUpdateWait(w)
	if err != nil || w == ended {
		return err
	}
	return saveUpdateRow(ctx, r, settingUpdateCheckWait, ended)
}

func readUpdateState(ctx context.Context, r Repo) (st updateState, err error) {
	err = readUpdateRow(ctx, r, settingUpdateCheck, &st)
	return st, err
}

func readUpdateWait(ctx context.Context, r Repo) (w updateWait, err error) {
	err = readUpdateRow(ctx, r, settingUpdateCheckWait, &w)
	return w, err
}

// readUpdateRow leaves v as it is when there is no row.
func readUpdateRow(ctx context.Context, r Repo, key string, v any) error {
	raw, err := r.GetSetting(ctx, key)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(raw), v); err != nil {
		return kernel.Internal(err, "read the update check's %s", key)
	}
	return nil
}

func saveUpdateRow(ctx context.Context, r Repo, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return kernel.Internal(err, "store the update check's %s", key)
	}
	return r.SetSetting(ctx, key, string(b))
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
