//go:build linux || darwin

package control

import (
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

type hasFile interface{ File() (*os.File, error) }

func fileOf(t *testing.T, l hasFile) *os.File {
	t.Helper()
	f, err := l.File()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestOnlyTheControlSocketIsTaken(t *testing.T) {
	l, path := socket(t)
	f := fileOf(t, l)
	good, err := listenerOf(f, path)
	if err != nil {
		t.Fatal(err)
	}
	good.Close()
	if _, err := os.Lstat(path); err != nil {
		t.Errorf("closing it removed the socket the service manager made: %v", err)
	}

	if _, err := listenerOf(f, path+"x"); err == nil {
		t.Error("another path is taken")
	}
	for _, mode := range []os.FileMode{0o660, 0o606, 0o666, 0o700, 0o400} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if _, err := listenerOf(f, path); err == nil {
			t.Errorf("taken with mode %o", mode)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := listenerOf(f, path); err == nil {
		t.Error("taken with nothing at its path")
	}
	if err := os.WriteFile(path, nil, socketMode); err != nil {
		t.Fatal(err)
	}
	if _, err := listenerOf(f, path); err == nil {
		t.Error("taken with a file at its path")
	}
	if _, err := listenerOf(must(os.Open(path)), path); err == nil {
		t.Error("a plain file is taken")
	}

	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	if _, err := listenerOf(fileOf(t, tcp.(*net.TCPListener)), tcp.Addr().String()); err == nil {
		t.Error("a network port is taken")
	}
}

func must(f *os.File, err error) *os.File {
	if err != nil {
		panic(err)
	}
	return f
}

// TestMain plays the started helper when a test, or a real systemd, runs
// this program so: it serves what Listener gives until it is ended.
func TestMain(m *testing.M) {
	if os.Getenv("CONTROL_TEST_SERVE") == "" {
		os.Exit(m.Run())
	}
	os.Exit(served())
}

func served() int {
	l, err := Listener()
	if err != nil {
		os.Stderr.WriteString("refused: " + err.Error() + "\n")
		return 3
	}
	for _, name := range []string{"LISTEN_PID", "LISTEN_FDS", "LISTEN_FDNAMES", "LISTEN_PIDFDID"} {
		if _, there := os.LookupEnv(name); there {
			os.Stderr.WriteString("still set: " + name + "\n")
			return 4
		}
	}
	return serveTrial(l)
}

// TestListenerWithoutAServiceManager starts the program the ways systemd does
// not. Only a real one makes the socket at its path.
func TestListenerWithoutAServiceManager(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("launchd has no such words")
	}
	l, _ := socket(t)
	for name, c := range map[string]struct{ script, says string }{
		"by hand":               {`exec "$0"`, "handed over no control socket"},
		"for another process":   {`LISTEN_PID=1 LISTEN_FDS=1 exec "$0"`, "handed over no control socket"},
		"with two sockets":      {`LISTEN_PID=$$ LISTEN_FDS=2 exec "$0"`, "handed over no control socket"},
		"with no socket":        {`LISTEN_PID=$$ LISTEN_FDS=0 exec "$0"`, "handed over no control socket"},
		"with another socket":   {`LISTEN_PID=$$ LISTEN_FDS=1 exec "$0"`, "another socket than /run/cadenza-keyhelper/control.sock"},
		"with something closed": {`LISTEN_PID=$$ LISTEN_FDS=1 exec "$0" 3<&-`, "handed over no listening socket"},
	} {
		cmd := exec.Command("/bin/sh", "-c", c.script, os.Args[0]) //nolint:gosec // G204: this test itself
		cmd.Env = []string{"CONTROL_TEST_SERVE=1"}
		cmd.ExtraFiles = []*os.File{fileOf(t, l)}
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), c.says) {
			t.Errorf("%s: %v, %s", name, err, out)
		}
	}
}

// serveTrial answers every message with yes, and what is opened with its own
// bytes. It speaks to this program's user, or to the one it is told.
func serveTrial(l net.Listener) int {
	uid, err := strconv.ParseUint(os.Getenv("CONTROL_TEST_SERVE"), 10, 32)
	if err != nil {
		return 5
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	err = Serve(ctx, l, uint32(uid), handler{
		do:   says(keywire.Reply{OK: true}),
		open: func(_ context.Context, _ string, c net.Conn) error { _, err := io.Copy(c, c); return err },
	})
	if err != nil {
		os.Stderr.WriteString(err.Error() + "\n")
		return 6
	}
	return 0
}
