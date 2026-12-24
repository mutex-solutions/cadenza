package relaypush_test

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/relaypush"
	"github.com/mutex-solutions/cadenza/internal/testkit/relaytest"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// vectorFile is shared with the relay's own tests (client/services/relay), so
// the Go server and the TypeScript relay agree on the protocol byte for byte.
const vectorFile = "../../../../client/services/relay/test/vector.json"

// Vector is one signed push and what the relay must forward for it.
type Vector struct {
	HandleKey string            `json:"handle_key"` // base64url, the relay's sealing key
	Handle    string            `json:"handle"`
	Key       string            `json:"key"`       // Cadenza-Key header
	Signature string            `json:"signature"` // Cadenza-Signature header
	Body      string            `json:"body"`
	Now       int64             `json:"now"` // the relay's clock, Unix seconds
	Expect    relaytest.Sealed  `json:"expect"`
	Push      map[string]string `json:"push"`  // kind and id forwarded
	Kinds     []string          `json:"kinds"` // every kind the server sends; the relay has words for each
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// makeVector signs a push the way Sender does, with fixed keys and clock.
func makeVector(t *testing.T) Vector {
	t.Helper()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32))
	server := relaypush.ServerID(key.Public().(ed25519.PublicKey))
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	sealed := relaytest.Sealed{Platform: "apns", Token: "apns-token-1", Server: server,
		Iat: now.Unix(), Exp: now.Unix() + relaypush.HandleTTLSeconds}
	handle, err := relaytest.SealWithIV(handleKey, bytes.Repeat([]byte{9}, 12), sealed)
	if err != nil {
		t.Fatal(err)
	}
	var got *http.Request
	var body bytes.Buffer
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		_, _ = body.ReadFrom(r.Body)
	}))
	defer srv.Close()
	s, _ := relaypush.New(relaypush.Config{URL: srv.URL, Key: key, Now: func() time.Time { return now }})
	tok, _ := json.Marshal(relaypush.Token{Handle: handle})
	if _, err := s.Send(ctx, tok, notify.Message{Kind: "review", ThreadID: "t_abc", Badge: 2, Title: "never sent"}); err != nil {
		t.Fatal(err)
	}
	return Vector{HandleKey: b64(handleKey), Handle: handle, Key: got.Header.Get(relaypush.HeaderKey),
		Signature: got.Header.Get(relaypush.HeaderSignature), Body: body.String(), Now: now.Unix(), Expect: sealed,
		Push: map[string]string{"kind": "review", "id": "t_abc"}, Kinds: notifydomain.Kinds}
}

// TestProtocolVector keeps the shared vector in step with the Go sender.
// CADENZA_UPDATE_VECTOR=1 rewrites it after a deliberate protocol change.
func TestProtocolVector(t *testing.T) {
	v := makeVector(t)
	want, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if os.Getenv("CADENZA_UPDATE_VECTOR") == "1" {
		if err := os.WriteFile(vectorFile, want, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	have, err := os.ReadFile(vectorFile)
	if err != nil || !bytes.Equal(have, want) {
		t.Fatalf("%s is out of date with the Go sender (rerun with CADENZA_UPDATE_VECTOR=1): %v", vectorFile, err)
	}
	relay := relaytest.New(handleKey, func() time.Time { return time.Unix(v.Now, 0) })
	req := httptest.NewRequest(http.MethodPost, relaypush.PathPush, bytes.NewBufferString(v.Body))
	req.Header.Set(relaypush.HeaderKey, v.Key)
	req.Header.Set(relaypush.HeaderSignature, v.Signature)
	rec := httptest.NewRecorder()
	relay.ServeHTTP(rec, req)
	if d := relay.Delivered(); rec.Code != http.StatusAccepted || len(d) != 1 || d[0].Token != "apns-token-1" {
		t.Fatalf("the stand-in accepts the vector: %d %+v", rec.Code, d)
	}
}
