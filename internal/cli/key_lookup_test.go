package cli

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestKeyLookupStartsOverOnEveryRun(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}} {
		a, _, _, _ := newHelpApp(t)
		a.keys.on = true
		if _, ok := a.endpoint("key-ask"); !ok {
			t.Fatal("key-ask missing while on")
		}
		a.Run(args)
		if _, ok := a.endpoint("key-ask"); ok {
			t.Errorf("key-ask still found after Run(%q)", args)
		}
	}
}

func TestKeyLookupForgetsAnEarlierYes(t *testing.T) {
	a, _, _, _ := newHelpApp(t)
	if err := a.saveConfig(&Config{Server: "https://example.com"}, "machine-key"); err != nil {
		t.Fatal(err)
	}
	set := "on"
	a.Getenv = func(k string) string { return map[string]string{"CADENZA_AGENT_KEYS": set}[k] }
	a.HTTP = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"features":["agent-keys-v2"]}`))}, nil
	})}
	if on, err := a.agentKeysOn(t.Context(), nil); !on || err != nil {
		t.Fatal("the server offered keys")
	}
	set = "off"
	if on, _ := a.agentKeysOn(t.Context(), nil); on {
		t.Fatal("command still on")
	}
	if _, ok := a.endpoint("key-ask"); ok {
		t.Fatal("key-ask still found after switching off")
	}
}
