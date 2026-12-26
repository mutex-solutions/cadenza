package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Run as "serve", as the rehearsal starts a server, this program is one that does not stop when told to.
func TestMain(m *testing.M) {
	if slices.Equal(os.Args[1:], []string{"serve"}) {
		signal.Ignore(syscall.SIGTERM)
		fmt.Println("closing the database")
		stuckServer()
	}
	if slices.Equal(os.Args[1:], []string{"answer"}) {
		answerLinks()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func stuckServer() {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	s := http.Server{Addr: os.Getenv("CADENZA_ADDR"), Handler: ok, ReadHeaderTimeout: time.Minute}
	fmt.Println(s.ListenAndServe())
}

func TestAServerThatDoesNotStopIsNamedAndSaysWhatItWasDoing(t *testing.T) {
	port, _, err := freePorts()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h := host{port: port, dumps: t.TempDir()}
	srv, _, err := h.start(t.Context(), program, site{dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.kill)
	err = srv.stopWithin(time.Millisecond)
	if err == nil || srv.running() {
		t.Fatalf("error %v, still running: %v", err, srv.running())
	}
	kept, _ := filepath.Glob(filepath.Join(h.dumps, "*"))
	if len(kept) != 1 {
		t.Fatalf("kept %q", kept)
	}
	for _, want := range []string{program, "closing the database", kept[0]} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q does not name %q", err, want)
		}
	}
	dump, err := os.ReadFile(kept[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dump), "stuckServer") {
		t.Errorf("what it was doing is missing: %s", dump)
	}
}

func TestAlarmsAreTheErrorsInTheLogEachOnce(t *testing.T) {
	log := filepath.Join(t.TempDir(), "server.log")
	lines := `10:17:02  INFO   GET /api/v1/library  200  4.09ms
10:17:03  ERROR  the copy c_aaaaaaaaaaaa was not kept
10:17:04  ERROR  the copy c_bbbbbbbbbbbb was not kept
time=2026-12-25T10:17:05Z level=ERROR msg="no room"
10:17:06  INFO   a title with the word ERROR and panic in it
panic: nil map
`
	if err := os.WriteFile(log, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	want := []string{"the copy c_aaaaaaaaaaaa was not kept", `msg="no room"`, "nil map"}
	if got := alarms(log); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
