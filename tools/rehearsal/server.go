package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const (
	startLimit = 5 * time.Minute
	stopLimit  = time.Minute
	dumpLimit  = 10 * time.Second
	poll       = 10 * time.Millisecond
)

// errEnded is a server program that ended without an error.
var errEnded = errors.New("no error")

// errGone is a server that ended before it was healthy.
var errGone = errors.New("the server ended by itself")

// host is where the rehearsal's servers run: one after another at the same
// address, as on the real computer.
type host struct {
	port  int
	smtp  string // host:port of the mail sink
	relay string // the push relay stand-in's address
	dumps string // the folder for what a server that did not stop was doing
	// locked is CADENZA_MODE=public, as on Hosted; the seeder needs the mode open.
	locked bool
}

func (h host) url() string { return fmt.Sprintf("http://localhost:%d", h.port) }

// server is one running program on one site's data.
type server struct {
	cmd     *exec.Cmd
	log     string
	dumps   string
	started time.Time
	done    chan struct{}
	err     error
}

func (h host) env(s site) []string {
	env := []string{
		"PATH=/usr/bin:/bin", "HOME=" + s.dir, "TMPDIR=" + os.TempDir(),
		"CADENZA_ADDR=127.0.0.1:" + fmt.Sprint(h.port), "CADENZA_PUBLIC_URL=" + h.url(), "CADENZA_WEB_URL=" + h.url(),
		"CADENZA_DATA_DIR=" + s.data(), "CADENZA_DATABASE=" + s.database(), "CADENZA_DATABASE_LOCK_WAIT=2m",
		"CADENZA_SMTP_URL=smtp://" + h.smtp, "CADENZA_SMTP_FROM=Cadenza <cadenza@rehearsal.test>",
		"CADENZA_SIGNUP=open", "CADENZA_QUOTA_ARTIFACTS=10000", "CADENZA_QUOTA_MB=2048",
		"CADENZA_TERMS_URL=https://rehearsal.test/terms", "CADENZA_TERMS_VERSION=rehearsal-1",
		"CADENZA_PUSH_RELAY=" + h.relay, "CADENZA_SHARE_HOSTS_LOOPBACK=1", "CADENZA_DISCOVERY=off",
	}
	if h.locked {
		env = append(env, "CADENZA_MODE=public")
	}
	return env
}

// spawn starts a server program and does not wait for it.
func (h host) spawn(bin string, s site) (*server, error) {
	srv := &server{log: filepath.Join(s.dir, "server.log"), dumps: h.dumps, done: make(chan struct{})}
	f, err := os.OpenFile(srv.log, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fmt.Fprintf(f, "--- %s\n", bin)
	srv.cmd = exec.Command(bin, "serve")
	srv.cmd.Env, srv.cmd.Dir, srv.cmd.Stdout, srv.cmd.Stderr = h.env(s), s.dir, f, f
	srv.started = time.Now()
	if err := srv.cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		if srv.err = srv.cmd.Wait(); srv.err == nil {
			srv.err = errEnded
		}
		close(srv.done)
	}()
	return srv, nil
}

// command runs one of the server program's own commands on a site, as the
// operator does, and returns the JSON it prints.
func (h host) command(ctx context.Context, bin string, s site, args ...string) (obj, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	var stdout, stderr strings.Builder
	cmd.Env, cmd.Dir, cmd.Stdout, cmd.Stderr = h.env(s), s.dir, &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s: %w: %s", strings.Join(args, " "), err, clip(stderr.String(), 500))
	}
	var out obj
	if err := json.Unmarshal([]byte(stdout.String()), &out); err != nil {
		return nil, fmt.Errorf("%s printed %q: %w", strings.Join(args, " "), clip(stdout.String(), 200), err)
	}
	return out, nil
}

// start is spawn and a wait until the server says it is healthy; it returns
// how long that took.
func (h host) start(ctx context.Context, bin string, s site) (*server, time.Duration, error) {
	srv, err := h.spawn(bin, s)
	if err != nil {
		return nil, 0, err
	}
	took, err := srv.healthy(ctx, h)
	if err != nil {
		srv.kill()
		return nil, 0, err
	}
	return srv, took, nil
}

func (s *server) healthy(ctx context.Context, h host) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()
	quick := &http.Client{Timeout: time.Second}
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/healthz", h.port), nil)
		if err != nil {
			return 0, err
		}
		if res, err := quick.Do(req); err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return time.Since(s.started), nil
			}
		}
		select {
		case <-s.done:
			return 0, fmt.Errorf("%w (%w): %s", errGone, s.err, s.tail())
		case <-ctx.Done():
			return 0, fmt.Errorf("the server was not healthy in time: %s", s.tail())
		case <-time.After(poll):
		}
	}
}

func (s *server) running() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

// stop ends the server as an update does.
func (s *server) stop() error { return s.stopWithin(stopLimit) }

func (s *server) stopWithin(limit time.Duration) error {
	if !s.running() {
		return fmt.Errorf("the server had ended by itself (%w): %s", s.err, s.tail())
	}
	if err := s.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		return err
	}
	select {
	case <-s.done:
	case <-time.After(limit):
		return s.stuck(limit)
	}
	if !errors.Is(s.err, errEnded) {
		return fmt.Errorf("the server stopped with an error (%w): %s", s.err, s.tail())
	}
	return nil
}

// stuck ends a server that did not stop and keeps what each of its goroutines
// was doing, which a Go program writes to its log on SIGQUIT: one that waits
// in an fsync has a slow disk, any other hangs.
func (s *server) stuck(limit time.Duration) error {
	said := s.tail()
	before, _ := os.ReadFile(s.log)
	_ = s.cmd.Process.Signal(syscall.SIGQUIT)
	select {
	case <-s.done:
	case <-time.After(dumpLimit):
		s.kill()
	}
	after, _ := os.ReadFile(s.log)
	doing := "what it was doing is in "
	f, err := os.CreateTemp(s.dumps, "did-not-stop-*.log")
	if err == nil {
		_, err = f.Write(after[min(len(before), len(after)):])
		err = errors.Join(err, f.Close())
		doing += f.Name()
	}
	if err != nil {
		doing = "what it was doing could not be kept: " + err.Error()
	}
	return fmt.Errorf("%s did not stop within %s of being told to; %s; its log ended with: %s", s.cmd.Path, limit, doing, said)
}

// kill ends the server as a crash or a power cut does.
func (s *server) kill() {
	if s.running() {
		_ = s.cmd.Process.Kill()
		<-s.done
	}
}

func (s *server) tail() string {
	b, _ := os.ReadFile(s.log)
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return clip(strings.Join(lines[max(0, len(lines)-6):], " | "), 1200)
}

// cleanUps are the last lines a server wrote about its start and its deleting.
func cleanUps(log string) string {
	b, err := os.ReadFile(log)
	if err != nil {
		return err.Error()
	}
	var out []string
	for line := range strings.SplitSeq(string(b), "\n") {
		if strings.Contains(line, "WARN") || strings.Contains(line, "ERROR") || strings.Contains(line, "delet") || strings.Contains(line, "sweep") || strings.HasPrefix(line, "---") {
			out = append(out, clip(line, 400))
		}
	}
	return strings.Join(out[max(0, len(out)-12):], " | ")
}

// alarm is how an error starts, in both of the server's log formats, or a crash.
var alarm = regexp.MustCompile(`^\d\d:\d\d:\d\d\s+ERROR\s+|\blevel=ERROR\s|^(?:panic|fatal error):\s`)

// alarms are the errors the servers wrote to their log.
func alarms(log string) []string {
	b, _ := os.ReadFile(log)
	seen := map[string]bool{}
	var out []string
	for line := range strings.SplitSeq(string(b), "\n") {
		at := alarm.FindStringIndex(line)
		if at == nil {
			continue
		}
		line = line[at[1]:]
		if key := idPattern.ReplaceAllString(line, "…"); !seen[key] {
			seen[key] = true
			out = append(out, clip(line, 300))
		}
	}
	return out
}
