package postgres

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// vanishedConn is a lock connection the network dropped on this side only:
// pings fail and closing it never reaches Postgres, whose session stays.
type vanishedConn struct{ heldConn }

func (vanishedConn) PingContext(context.Context) error {
	return errors.New("read tcp: connection timed out")
}

func (vanishedConn) Close() error { return nil }

// A second server is refused with who holds the lock and how to end it.
func TestOtherWriterErrorNamesTheHolder(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	first := openForTest(t, url)
	pid := first.writerFence.(*openWriterFence).open.PID()
	_, err := Open(context.Background(), url)
	if !errors.Is(err, sqlstore.ErrOtherWriter) {
		t.Fatalf("second open: %v", err)
	}
	for _, want := range []string{"only one may run at a time", "application cadenza-server", "state idle",
		"pg_terminate_backend(" + itoa(pid) + ")"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal lacks %q: %v", want, err)
		}
	}
}

// A restart while a dead server's session still holds the lock starts by
// itself once Postgres ends that session.
func TestOpenWaitingStartsOnceTheHolderEnds(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	admin := openAdmin(t, url)
	dead := openForTest(t, url)
	pid := dead.writerFence.(*openWriterFence).open.PID()
	opened := make(chan error, 1)
	go func() {
		s, err := OpenWaiting(ctx, url, nil, WriterWait{For: time.Minute, Every: 20 * time.Millisecond})
		if err == nil {
			err = s.Close()
		}
		opened <- err
	}()
	select {
	case err := <-opened:
		t.Fatalf("opened while the lock was held: %v", err)
	default:
	}
	if _, err := admin.ExecContext(ctx, "SELECT pg_terminate_backend($1)", pid); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-opened:
		if err != nil {
			t.Fatalf("open after the holder ended: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the waiting open did not start after the holder ended")
	}
}

// The incident: the lock connection vanished on the server's side while
// Postgres kept its session. Renewing ends exactly that session and takes the
// lock again, instead of stopping the server.
func TestClaimWriterEndsItsOwnVanishedSession(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	admin := openAdmin(t, url)
	s := openForTest(t, url)
	conn := s.writerFence.(*openWriterFence).takeOpen()
	t.Cleanup(func() { conn.Close() })
	c := &writerClaim{conn: vanishedConn{conn}, timeout: writerCheckTimeout, attempts: 1,
		ping:      func(ctx context.Context, conn heldConn) error { return conn.PingContext(ctx) },
		reconnect: s.takeWriterConn, endStale: s.endStaleSession, wait: sleepContext}
	if err := c.renew(ctx); err != nil {
		t.Fatalf("renew with the old session still open: %v", err)
	}
	t.Cleanup(func() { c.conn.Close() })
	if pids := lockPIDs(ctx, t, admin); len(pids) != 1 || pids[0] != int(c.conn.PID()) || c.conn.PID() == conn.PID() {
		t.Fatalf("lock held by %v, want only the new session %d", pids, c.conn.PID())
	}
}

// Only the very session that held this server's lock is ended: a live
// session whose start time differs (another server, or a reused pid) is left
// alone and keeps the lock.
func TestEndStaleSessionLeavesOtherSessions(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	admin := openAdmin(t, url)
	s := openForTest(t, url)
	held := s.writerFence.(*openWriterFence).open.(*lockConn)
	other := &lockConn{pid: held.pid, started: held.started.Add(-time.Second)}
	ended, err := s.endStaleSession(ctx, other)
	if err != nil || ended {
		t.Fatalf("ended another session: %v, %v", ended, err)
	}
	if pids := lockPIDs(ctx, t, admin); len(pids) != 1 || pids[0] != int(held.pid) {
		t.Fatalf("lock held by %v, want %d", pids, held.pid)
	}
}

// Postgres ends the lock session of a server that stopped checking it, and
// every connection carries the keepalive settings.
func TestWriterSessionSettings(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	s := openForTest(t, url)
	var count, userTimeout, appName, idle string
	var socket bool
	if err := s.p.Write.QueryRowContext(ctx, "SELECT current_setting('tcp_keepalives_count'), current_setting('tcp_user_timeout'),"+
		" current_setting('application_name'), current_setting('idle_session_timeout'), inet_server_addr() IS NULL").
		Scan(&count, &userTimeout, &appName, &idle, &socket); err != nil {
		t.Fatal(err)
	}
	// Over a Unix socket Postgres has no TCP settings and reports them as 0.
	if !socket && (count != "6" || userTimeout != "60000") {
		t.Fatalf("pool connection over TCP: tcp_keepalives_count %q, tcp_user_timeout %q", count, userTimeout)
	}
	if appName != applicationName || idle != "0" {
		t.Fatalf("pool connection: application_name %q, idle_session_timeout %q", appName, idle)
	}
	conn := s.writerFence.(*openWriterFence).takeOpen().(*lockConn)
	t.Cleanup(func() { conn.Close() })
	if err := armIdleTimeout(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, "SELECT current_setting('idle_session_timeout')").Scan(&idle); err != nil {
		t.Fatal(err)
	}
	if idle != "1min" {
		t.Fatalf("lock connection idle_session_timeout = %q, want 1min", idle)
	}
}

func itoa(n int32) string { return strconv.Itoa(int(n)) }
