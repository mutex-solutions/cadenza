package kernel

import (
	"bytes"
	"testing"
)

func TestPlainJSONReusesResponseBuffer(t *testing.T) {
	in := bytes.Repeat([]byte(`{"html":"\u003cp\u003e\\u003c \u0026 \n\u003c/p\u003e"}`+"\n"), 200)
	want := bytes.Repeat([]byte(`{"html":"<p>\\u003c & \n</p>"}`+"\n"), 200)
	got := PlainJSON(in)
	if !bytes.Equal(got, want) {
		t.Fatal("changed an escape or lost a response field")
	}
	if &got[0] != &in[0] {
		t.Fatal("allocated a second response buffer for escaped HTML")
	}
}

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
