package postgres

import (
	"testing"
)

// Every connection asks Postgres to probe a silent client, so a dead
// server's session (and the writer lock it holds) ends within minutes.
func TestConnConfigAddsKeepalives(t *testing.T) {
	cfg, err := connConfig("postgres://u:p@db.example.com:5432/cadenza?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"tcp_keepalives_idle": "30", "tcp_keepalives_interval": "10", "tcp_keepalives_count": "6",
		"tcp_user_timeout": "60000", "application_name": "cadenza-server",
	}
	for k, v := range want {
		if got := cfg.RuntimeParams[k]; got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if cfg.DialFunc == nil {
		t.Fatal("no dialer with client-side keepalives")
	}
}

// What the operator put in CADENZA_DATABASE wins, as a parameter or inside
// options.
func TestConnConfigKeepsTheOperatorsSettings(t *testing.T) {
	cfg, err := connConfig("postgres://u:p@db.example.com/cadenza?tcp_keepalives_idle=120&application_name=mine" +
		"&options=-c%20tcp_user_timeout%3D5000")
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.RuntimeParams["tcp_keepalives_idle"]; got != "120" {
		t.Errorf("tcp_keepalives_idle = %q, want the operator's 120", got)
	}
	if got := cfg.RuntimeParams["application_name"]; got != "mine" {
		t.Errorf("application_name = %q, want the operator's", got)
	}
	if _, set := cfg.RuntimeParams["tcp_user_timeout"]; set {
		t.Error("tcp_user_timeout set beside the operator's options")
	}
	if got := cfg.RuntimeParams["tcp_keepalives_count"]; got != "6" {
		t.Errorf("tcp_keepalives_count = %q, want the default 6", got)
	}
}

func TestConnConfigRefusesABadURL(t *testing.T) {
	if _, err := openDB("postgres://u:p@db.example.com:notaport/cadenza", nil); err == nil {
		t.Fatal("a bad URL opened")
	}
}
