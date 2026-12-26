//go:build !windows

package cli

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpProcessEnv makes this test binary run as `cadenza mcp`, a process of its
// own that a signal can end.
const mcpProcessEnv = "CADENZA_TEST_MCP_PROCESS"

func TestMain(m *testing.M) {
	if os.Getenv(mcpProcessEnv) != "" {
		os.Exit(NewApp("0.1.0").Run([]string{"mcp"}))
	}
	os.Exit(m.Run())
}

// A client that ends the program with a signal leaves no key behind, also
// while a wait is running.
func TestASignalEndsTheMCPClientsSession(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP} {
		t.Run(sig.String(), func(t *testing.T) {
			w, f := noOwnSession(t), newFakeAPI(t)
			must(t, w.app(io.Discard).saveConfig(&Config{Server: f.srv.URL, MachineName: "vm-03"}, "machine-key"))
			f.answer("POST /api/v1/sessions", map[string]string{"session_key": "session-key"})
			waits := make(chan struct{})
			f.handle("GET /api/v1/questions/q_1/wait", waitUntilLeft(waits))

			cmd := exec.Command(os.Args[0]) //nolint:gosec // this test binary itself
			cmd.Env = []string{mcpProcessEnv + "=1", noGuideRefreshEnv + "=1", "HOME=" + w.dir, "CADENZA_CONFIG_DIR=" + filepath.Join(w.dir, "config")}
			cmd.Dir = w.dir
			in, err := cmd.StdinPipe()
			must(t, err)
			out, err := cmd.StdoutPipe()
			must(t, err)
			must(t, cmd.Start())
			t.Cleanup(func() { _ = cmd.Process.Kill() })
			cs, err := mcp.NewClient(&mcp.Implementation{Name: "Claude Desktop", Version: "1"}, nil).
				Connect(t.Context(), &mcp.IOTransport{Reader: out, Writer: in}, nil)
			must(t, err)
			go func() {
				_, _ = cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "wait", Arguments: map[string]any{"question_id": "q_1"}})
			}()
			<-waits
			eq(t, "keys while it runs", w.sessionKeys(), 1)
			start := time.Now()
			must(t, cmd.Process.Signal(sig))
			if err := cmd.Wait(); err != nil {
				t.Errorf("exit: %v", err)
			}
			if took := time.Since(start); took > 20*time.Second {
				t.Errorf("the wait held it for %s", took)
			}
			eq(t, "keys", w.sessionKeys(), 0)
			eq(t, "asked to end it", f.called("DELETE /api/v1/session"), 1)
		})
	}
}
