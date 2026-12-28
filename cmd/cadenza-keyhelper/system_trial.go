//go:build keyhelpertrial

package main

import (
	"context"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/grant"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// thisSystem is a folder that stands for the computer, so that tests can run
// this program without root. Only a program built with the tag keyhelpertrial
// has it; none that is shipped is. In the folder CADENZA_KEYHELPER_TRIAL:
//
//	state/   the helper's own folder
//	allowed  the name and the number of the user who may ask
//	self     the number of the account it runs under, as far as serve asks
//	admin    what root's job would answer, read at each question
//	service  the address that stands for every service
//	later    seconds its two clocks are ahead, read at each look; none when missing
//	authority.pem  whose certificates it trusts, instead of the system's
//
// Its control socket is the open file 3. The authority counts only with
// GODEBUG=x509usefallbackroots=1: a Mac has no other way to name one.
func thisSystem() system {
	dir := os.Getenv("CADENZA_KEYHELPER_TRIAL")
	read := func(name string) (string, error) {
		b, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // G703: the folder of the trial
		return strings.TrimSpace(string(b)), err
	}
	authority, _ := read("authority.pem")
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM([]byte(authority))
	x509.SetFallbackRoots(roots)
	s := system{state: filepath.Join(dir, "state")}
	if self, err := read("self"); err == nil {
		_, _ = fmt.Sscan(self, &s.self) // 0 is refused
	}
	var mayAsk uint32
	s.allowed = func() (user string, uid uint32, err error) {
		line, err := read("allowed")
		if err == nil {
			_, err = fmt.Sscan(line, &user, &uid)
		}
		mayAsk = uid
		return user, uid, err
	}
	s.listener = func() (net.Listener, error) {
		f := os.NewFile(3, "control socket")
		defer f.Close()
		return net.FileListener(f)
	}
	s.facts = func(_ context.Context, uid uint32) keywire.Admin {
		if uid != mayAsk {
			return keywire.AdminYes // the question is about the user who may ask, and nobody else
		}
		said, _ := read("admin")
		return keywire.Strongest(keywire.Admin(said))
	}
	s.dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
		at, err := read("service")
		if err != nil {
			return nil, err
		}
		return (&net.Dialer{}).DialContext(ctx, network, at)
	}
	s.clock = later{grant.NewClock(), func() time.Duration {
		said, _ := read("later")
		seconds, _ := strconv.Atoi(said)
		return time.Duration(seconds) * time.Second
	}}
	return s
}

// later is a clock that is ahead.
type later struct {
	keyhelper.Clock
	by func() time.Duration
}

func (l later) Now() time.Time       { return l.Clock.Now().Add(l.by()) }
func (l later) Awake() time.Duration { return l.Clock.Awake() + l.by() }
