package app

import (
	"strings"
	"testing"
)

// Only 1 switches these on. Any other word is passed over as it always was,
// and the start says so, without the word: it may be a secret that slipped.
func TestOnlyOneSwitchesTheseOn(t *testing.T) {
	on := map[string]func(Config) bool{
		"CADENZA_AUTO_SECRET_KEY":      func(c Config) bool { return c.autoKey != "" },
		"CADENZA_EXPO":                 func(c Config) bool { return c.ExpoEnabled },
		"CADENZA_S3_CORS":              func(c Config) bool { return c.S3.SetCORS },
		"CADENZA_SHARE_HOSTS_LOOPBACK": func(c Config) bool { return c.ShareHostsLoopback },
		"CADENZA_SSO_ALLOW_HTTP":       func(c Config) bool { return c.SSOAllowHTTP },
		"CADENZA_SSO_ALLOW_LOOPBACK":   func(c Config) bool { return c.SSOAllowLoopback },
	}
	for name, is := range on {
		for word, want := range map[string]struct{ on, said bool }{
			"": {}, "0": {}, "off": {}, "False": {}, "no": {}, "1": {on: true},
			"true": {said: true}, "on": {said: true}, "YES": {said: true}, "hunter2": {said: true},
			"  YeS ": {said: true}, " No ": {}, `"1"`: {said: true},
		} {
			vars := map[string]string{name: word, "CADENZA_DATA_DIR": t.TempDir()}
			said := saidAtStart(t, vars, false)
			if got := strings.Contains(said, "the value of "+name+" is ignored"); got != want.said {
				t.Errorf("%s=%q: said %v, want %v\n%s", name, word, got, want.said, said)
			}
			if strings.Contains(said, "hunter2") {
				t.Errorf("%s: the start repeats the value\n%s", name, said)
			}
			c, err := LoadConfig(env(vars))
			if err != nil {
				t.Fatalf("%s=%q: %v", name, word, err)
			}
			if is(c) != want.on {
				t.Errorf("%s=%q: on %v, want %v", name, word, is(c), want.on)
			}
		}
	}
	// The automatic key takes the 1 as it stands; a space beside it is said.
	for word, want := range map[string]bool{"1": false, " 1 ": true} {
		vars := map[string]string{"CADENZA_AUTO_SECRET_KEY": word, "CADENZA_DATA_DIR": t.TempDir()}
		if said := saidAtStart(t, vars, false); strings.Contains(said, "CADENZA_AUTO_SECRET_KEY is ignored") != want {
			t.Errorf("CADENZA_AUTO_SECRET_KEY=%q: want it said %v\n%s", word, want, said)
		}
	}
}
