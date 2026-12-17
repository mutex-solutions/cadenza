package spec

import (
	"encoding/json"
	"testing"
)

// The login handler writes a SigninOutput; LoginOutput is what clients read
// it as, so a second factor must survive the trip and no token appear.
func TestLoginOutputReadsWhatLoginWrites(t *testing.T) {
	cases := []struct {
		name string
		in   SigninOutput
		want LoginOutput
	}{
		{"signed in", SigninOutput{Token: "tok", Expires: 42}, LoginOutput{Token: "tok", Expires: 42}},
		{"needs the passkey too", SigninOutput{SecondFactor: "passkey"}, LoginOutput{SecondFactor: "passkey"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw, err := json.Marshal(c.in)
			if err != nil {
				t.Fatal(err)
			}
			var got LoginOutput
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Fatalf("got %+v, want %+v (wire %s)", got, c.want, raw)
			}
		})
	}
}
