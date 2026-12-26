package kernel

import "testing"

func TestPlainJSONChangesOnlyHTMLEscapes(t *testing.T) {
	for in, want := range map[string]string{
		`{"a":"\u003cp\u003e \u0026 \u003C"}`: `{"a":"<p> & <"}`,
		`"\\u003c"`:                           `"\\u003c"`,
		`"\\\u003c"`:                          `"\\<"`,
		`"\u2028 \u0022 \" \u0000"`:           `"\u2028 \u0022 \" \u0000"`,
		`"é \u003`:                            `"é \u003`,
		`"\`:                                  `"\`,
		`[]`:                                  `[]`,
	} {
		if got := string(PlainJSON([]byte(in))); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}
