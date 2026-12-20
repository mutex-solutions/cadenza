package relaypush_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/relaypush"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// TestLiveRelay runs against the real relay code, started locally with
//
//	cd client/services/relay && RELAY_FAKE_UPSTREAM=1 node src/dev.ts
//	CADENZA_RELAY_E2E_URL=http://localhost:8787 go test -run LiveRelay ./internal/infrastructure/push/relaypush
//
// It is skipped unless CADENZA_RELAY_E2E_URL is set, so `make check` stays
// free of outside processes.
func TestLiveRelay(t *testing.T) {
	base := os.Getenv("CADENZA_RELAY_E2E_URL")
	if base == "" {
		t.Skip("set CADENZA_RELAY_E2E_URL to a relay started with RELAY_FAKE_UPSTREAM=1")
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := relaypush.New(relaypush.Config{URL: base, Key: key})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"platform": "fcm", "token": "live-token", "server": s.ServerID()})
	resp, err := http.Post(base+relaypush.PathHandles, "application/json", bytes.NewReader(body)) //nolint:gosec // the developer chose this local relay
	if err != nil {
		t.Fatal(err)
	}
	var tok relaypush.Token
	_ = json.NewDecoder(resp.Body).Decode(&tok)
	resp.Body.Close()
	raw, _ := json.Marshal(tok)
	msg := notify.Message{Kind: notifydomain.KindQuestion, Title: "secret title", Body: "secret body", ThreadID: "t_live", Badge: 5}
	if res, err := s.Send(ctx, raw, msg); err != nil || res.Gone {
		t.Fatalf("send through the relay: %+v %v", res, err)
	}
	resp, err = http.Get(base + "/_dev/delivered") //nolint:gosec // the developer chose this local relay
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil || len(got) == 0 {
		t.Fatalf("delivered %v %v", got, err)
	}
	last := got[len(got)-1]
	if last["token"] != "live-token" || last["kind"] != "question" || last["id"] != "t_live" || last["badge"] != float64(5) || len(last) != 5 {
		t.Fatalf("the relay forwarded %v", last)
	}
}
