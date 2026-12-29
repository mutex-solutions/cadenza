package app

import (
	"strings"
	"testing"
)

// Every on/off setting is read the same way: in small letters or capitals, in
// the words people use, and any other word stops the start with the setting's
// name and the words it takes.
func TestSwitchesAreReadTheSameWay(t *testing.T) {
	for name, on := range map[string]func(Config) bool{
		"CADENZA_HOSTED":        func(c Config) bool { return !c.HostedOff },
		"CADENZA_FAIR_USE":      func(c Config) bool { return !c.Accounts.FairUseOff },
		"CADENZA_DISCOVERY":     func(c Config) bool { return c.Discovery },
		"CADENZA_WEB_SOURCES":   func(c Config) bool { return c.WebSources },
		"CADENZA_HOME_PASSWORD": func(c Config) bool { return c.HomePassword != nil && *c.HomePassword },
	} {
		vars := map[string]string{name: ""}
		for word, want := range map[string]bool{
			"on": true, "ON": true, " On ": true, "true": true, "Yes": true, "1": true,
			"off": false, "OFF": false, " Off ": false, "false": false, "FALSE": false, "no": false, "0": false,
		} {
			vars[name] = word
			c, err := LoadConfig(env(vars))
			if err != nil {
				t.Errorf("%s=%q: %v", name, word, err)
			} else if on(c) != want {
				t.Errorf("%s=%q is read as on: %v", name, word, !want)
			}
		}
		for _, word := range []string{"of", "2", "disabled", "null"} {
			vars[name] = word
			if _, err := LoadConfig(env(vars)); err == nil || !strings.Contains(err.Error(), name+" must be on or off") {
				t.Errorf("%s=%q: want an error that names the setting, got %v", name, word, err)
			}
		}
	}
}

func TestHostedAndTheRelayAreOnUnlessSwitchedOff(t *testing.T) {
	c, err := LoadConfig(env(nil))
	if err != nil || c.HostedOff || c.PushRelay != DefaultPushRelay {
		t.Fatalf("unset: hosted off %v, relay %q, %v", c.HostedOff, c.PushRelay, err)
	}
	for _, word := range []string{"off", "OFF", "Off"} {
		if c, err := LoadConfig(env(map[string]string{"CADENZA_PUSH_RELAY": word})); err != nil || c.PushRelay != "" {
			t.Errorf("CADENZA_PUSH_RELAY=%s: relay %q, %v", word, c.PushRelay, err)
		}
	}
}
