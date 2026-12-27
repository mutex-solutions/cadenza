// Measure idle handlers without sockets and check their subscriptions go away.
package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"testing"
	"testing/synctest"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

func TestIdleStreamsReleaseSubscriptions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const n = 100
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		bus := eventlog.NewBus(0)
		a := New(Deps{Bus: bus})
		defer a.StopStreams()
		p := &accessdomain.Principal{Owner: "o_1"}
		memory := func() float64 {
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			return float64(m.HeapAlloc + m.StackInuse)
		}
		before := memory()
		for range n {
			go func() {
				r := httptest.NewRequestWithContext(ctx, "GET", "/api/v1/events/stream", nil)
				if err := a.stream(&streamWriter{header: http.Header{}}, r, p); err != nil {
					t.Error(err)
				}
			}()
		}
		synctest.Wait()
		if a.Streams() != n || bus.Len() != n {
			t.Fatalf("streams=%d subscriptions=%d", a.Streams(), bus.Len())
		}
		t.Logf("event=%d bytes, idle heap and stack delta=%.0f bytes/stream", reflect.TypeFor[eventlogdomain.Event]().Size(), (memory()-before)/n)
		cancel()
		synctest.Wait()
		if a.Streams() != 0 || bus.Len() != 0 {
			t.Errorf("after cancellation: streams=%d subscriptions=%d", a.Streams(), bus.Len())
		}
	})
}
