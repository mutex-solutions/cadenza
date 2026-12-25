package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/relaytest"
)

// relay is the push relay's stand-in, reachable by the servers. No push
// leaves this computer.
type relay struct {
	*relaytest.Relay
	url    string
	server *http.Server
}

// phone is a push token somebody registered before the upgrade.
type phone struct {
	who   *person
	token string
}

func openRelay() (*relay, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	r := &relay{Relay: relaytest.New(key, time.Now), url: "http://" + l.Addr().String()}
	r.server = &http.Server{Handler: r.Relay, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = r.server.Serve(l) }()
	return r, nil
}

func (r *relay) close() { _ = r.server.Close() }

// handle asks for what an app stores at its server instead of its push token.
func (r *relay) handle(ctx context.Context, token, server string) (string, error) {
	body, err := json.Marshal(obj{"platform": "fcm", "token": token, "server": server})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url+"/v1/handles", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var out obj
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("the relay answered %d: %w", res.StatusCode, err)
	}
	return out.str("handle"), nil
}

// pushes counts what reached each phone.
func (r *relay) pushes() map[string]int {
	out := map[string]int{}
	for _, d := range r.Delivered() {
		out[d.Token]++
	}
	return out
}
