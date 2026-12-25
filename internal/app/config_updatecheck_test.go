package app

import "testing"

func TestUpdateCheckFromTheEnvironment(t *testing.T) {
	for _, c := range []struct{ value, doNotTrack, method, mode, wantMethod string }{
		{"", "", "", "on", ""},
		{"on", "", "compose", "on", "compose"},
		{" Log ", "0", "", "log", ""},
		{"on", "false", "site-7", "on", ""},
		{"off", "", "", "off", ""},
		{"OFF", "", "", "off", ""},
		{"true", "", "", "off", ""}, // not known: off
		{"0", "", "", "off", ""},
		{"on", "1", "compose", "off", "compose"}, // DO_NOT_TRACK wins
		{"log", "true", "", "off", ""},
		{"", "yes", "", "off", ""},
	} {
		env := map[string]string{"CADENZA_UPDATE_CHECK": c.value, "DO_NOT_TRACK": c.doNotTrack, "CADENZA_INSTALL_METHOD": c.method}
		got, err := LoadConfig(func(k string) string { return env[k] })
		if err != nil {
			t.Fatal(err)
		}
		if got.UpdateCheck != c.mode || got.InstallMethod != c.wantMethod || got.accountConfig().UpdateCheck != c.mode {
			t.Errorf("%+v: got %q and %q", c, got.UpdateCheck, got.InstallMethod)
		}
	}
}
