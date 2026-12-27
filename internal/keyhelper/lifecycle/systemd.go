package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

const systemctl = "/usr/bin/systemctl"

// systemd reads its units from dirs; the first is the administrator's own.
type systemd struct {
	places keyhelper.Places
	dirs   []string
	run    runner
}

// recheckPath is the unit that starts root's job when the helper asks.
func (s systemd) recheckPath() string {
	return strings.TrimSuffix(s.places.RecheckUnit, ".service") + ".path"
}

func (s systemd) stop(ctx context.Context, all bool) error {
	// The socket first, or it would start the service again.
	units := []string{s.places.SocketUnit, s.places.Service}
	if all {
		units = append(units, s.recheckPath(), s.places.RecheckUnit)
	}
	_, failed := s.run(ctx, systemctl, append([]string{"stop"}, units...)...)
	// It fails for a unit that isn't there, too. What counts is what runs.
	for _, unit := range units {
		state, err := s.run(ctx, systemctl, "show", "--property=ActiveState", "--value", unit)
		if err != nil {
			return errors.Join(failed, err)
		}
		if state != "inactive" && state != "failed" {
			return errors.Join(failed, fmt.Errorf("%s still runs (%.40q), so nothing was changed", unit, state))
		}
	}
	return nil
}

func (s systemd) dropIn() string { return path.Join(s.dirs[0], s.places.SocketUnit+".d") }

func (s systemd) letIn(uid uint32) error {
	if err := folder(s.dropIn()); err != nil {
		return err
	}
	return put(path.Join(s.dropIn(), "allowed-user.conf"), fmt.Sprintf("[Socket]\nSocketUser=%d\n", uid))
}

func (s systemd) start(ctx context.Context) error {
	for _, args := range [][]string{
		{"daemon-reload"},
		{"enable", s.recheckPath(), s.places.RecheckUnit, s.places.SocketUnit},
		{"start", s.places.RecheckUnit}, // waits: it makes the folders the helper asks in
		{"start", s.recheckPath()},
		{"start", s.places.SocketUnit},
		{"start", s.places.Service},
	} {
		if _, err := s.run(ctx, systemctl, args...); err != nil {
			return err
		}
	}
	return nil
}

func (s systemd) forget(ctx context.Context) error {
	var failed error
	for _, unit := range []string{s.places.SocketUnit, s.places.Service, s.recheckPath(), s.places.RecheckUnit} {
		for _, dir := range s.dirs {
			file := path.Join(dir, unit)
			if _, err := os.Lstat(file); err != nil {
				continue
			}
			_, err := s.run(ctx, systemctl, "disable", unit)
			failed = errors.Join(failed, err, os.RemoveAll(file))
		}
	}
	failed = errors.Join(failed, os.RemoveAll(s.dropIn()))
	_, err := s.run(ctx, systemctl, "daemon-reload")
	return errors.Join(failed, err)
}
