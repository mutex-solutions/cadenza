package gate

import (
	"strings"
	"testing"
	"testing/synctest"
)

// The service reads what the swapper let through, its own name and the end of
// the connection: the gate adds no header of its own. A program that names no
// client must not be named "Go-http-client" to the service.
func TestTheGateAddsNoHeaderOfItsOwn(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		if code := w.tunnel().ask(get); code != 200 {
			t.Fatalf("got %d", code)
		}
		synctest.Wait()
		w.mu.Lock()
		defer w.mu.Unlock()
		want := "GET /left-pad HTTP/1.1\r\nHost: " + name + "\r\nConnection: close\r\nAuthorization: Bearer " + theKey + "\r\n\r\n"
		if len(w.heads) != 1 || w.heads[0] != want {
			t.Errorf("the service read %q, want %q", w.heads, want)
		}
		if strings.Contains(strings.Join(w.heads, ""), "User-Agent") {
			t.Error("the gate named a client the program never named")
		}
	})
}

// A program that does name itself keeps its name.
func TestAProgramKeepsItsName(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		if code := w.tunnel().ask(strings.Replace(get, "\r\n\r\n", "\r\nUser-Agent: npm/11\r\n\r\n", 1)); code != 200 {
			t.Fatalf("got %d", code)
		}
		synctest.Wait()
		w.mu.Lock()
		defer w.mu.Unlock()
		if len(w.heads) != 1 || strings.Count(w.heads[0], "User-Agent: npm/11\r\n") != 1 {
			t.Errorf("the service read %q", w.heads)
		}
	})
}

// A swapper may make a request without a header map.
func TestARequestWithoutHeadersIsSent(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.swap.bare = true
		if code := w.tunnel().ask(get); code != 200 {
			t.Errorf("got %d", code)
		}
	})
}
