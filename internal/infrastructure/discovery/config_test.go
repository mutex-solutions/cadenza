package discovery

import "testing"

func TestNewRejectsInvalidConfig(t *testing.T) {
	cases := map[string]Config{
		"no server id": func() Config { c := validConfig(); c.ServerID = ""; return c }(),
		"bad mode":     func() Config { c := validConfig(); c.Mode = "cloud"; return c }(),
		"no name":      func() Config { c := validConfig(); c.Name = ""; return c }(),
		"no version":   func() Config { c := validConfig(); c.Version = ""; return c }(),
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := New(cfg); err == nil {
				t.Fatal("New accepted invalid config")
			}
		})
	}
	cfg := validConfig()
	cfg.Open = nil
	if _, err := New(cfg); err == nil {
		t.Fatal("New accepted a config without a transport opener")
	}
}

func TestNewFillsDefaults(t *testing.T) {
	cfg := validConfig()
	cfg.Log = nil
	cfg.Now = nil
	cfg.NewTicker = nil
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if a.cfg.Log == nil || a.now == nil || a.newTicker == nil {
		t.Fatalf("defaults not filled: %+v", a)
	}
	tk := a.newTicker(AnnounceInterval)
	tk.Stop()
}
