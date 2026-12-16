package discovery

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestProbeRoundTrip(t *testing.T) {
	in := Message{Cadenza: ProtocolVersion, Type: TypeProbe, Nonce: "aBcD_123-xyz"}
	b, err := in.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("server_id")) || bytes.Contains(b, []byte("url")) {
		t.Fatalf("a probe must carry only its nonce: %s", b)
	}
	out, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("decoded %+v, want %+v", out, in)
	}
}

func TestAnnounceRoundTrip(t *testing.T) {
	in := Message{Cadenza: ProtocolVersion, Type: TypeAnnounce, ServerID: "srv_abc", Name: "build-box",
		Mode: "local", URL: "http://192.168.1.5:8080", Version: "0.2.4"}
	b, err := in.Encode()
	if err != nil {
		t.Fatal(err)
	}
	out, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("decoded %+v, want %+v", out, in)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	if raw["cadenza"] != float64(1) || raw["type"] != TypeAnnounce || raw["name"] != "build-box" {
		t.Fatalf("wire fields: %s", b)
	}
}

func TestMessageValidation(t *testing.T) {
	long := strings.Repeat("a", maxNameLen+1)
	cases := []struct {
		name string
		msg  Message
		ok   bool
	}{
		{"valid probe", Message{Cadenza: 1, Type: TypeProbe, Nonce: "bm9uY2U"}, true},
		{"padded nonce", Message{Cadenza: 1, Type: TypeProbe, Nonce: "YW4="}, true},
		{"wrong version probe", Message{Cadenza: 2, Type: TypeProbe, Nonce: "bm9uY2U"}, false},
		{"missing nonce", Message{Cadenza: 1, Type: TypeProbe}, false},
		{"bad base64 length", Message{Cadenza: 1, Type: TypeProbe, Nonce: "a"}, false},
		{"bad nonce chars", Message{Cadenza: 1, Type: TypeProbe, Nonce: "a+b/c"}, false},
		{"only padding nonce", Message{Cadenza: 1, Type: TypeProbe, Nonce: "==="}, false},
		{"too much padding", Message{Cadenza: 1, Type: TypeProbe, Nonce: "abc==="}, false},
		{"long nonce", Message{Cadenza: 1, Type: TypeProbe, Nonce: strings.Repeat("a", maxNonceLen+1)}, false},
		{"unknown type", Message{Cadenza: 1, Type: "other"}, false},
		{"valid http announce", announceMessage("http://192.168.1.5:8080"), true},
		{"valid https announce", announceMessage("https://cadenza.example.com"), true},
		{"valid ipv6 announce", announceMessage("http://[fd00::1]:8080"), true},
		{"missing server id", func() Message { m := announceMessage("http://box:1"); m.ServerID = ""; return m }(), false},
		{"long server id", func() Message {
			m := announceMessage("http://box:1")
			m.ServerID = strings.Repeat("s", maxServerIDLen+1)
			return m
		}(), false},
		{"missing name", func() Message { m := announceMessage("http://box:1"); m.Name = " "; return m }(), false},
		{"long name", func() Message { m := announceMessage("http://box:1"); m.Name = long; return m }(), false},
		{"bad mode", func() Message { m := announceMessage("http://box:1"); m.Mode = "cloud"; return m }(), false},
		{"missing version", func() Message { m := announceMessage("http://box:1"); m.Version = ""; return m }(), false},
		{"long version", func() Message {
			m := announceMessage("http://box:1")
			m.Version = strings.Repeat("v", maxVersionLen+1)
			return m
		}(), false},
		{"missing url", func() Message { m := announceMessage(""); return m }(), false},
		{"ftp url", announceMessage("ftp://box:1"), false},
		{"url without host", announceMessage("http:///path"), false},
		{"url with userinfo", announceMessage("http://user:pass@box:1"), false},
		{"long url", announceMessage("http://box/" + strings.Repeat("a", maxURLLen)), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.msg.Validate()
			if (err == nil) != c.ok {
				t.Fatalf("Validate() error = %v, want ok=%v", err, c.ok)
			}
			if _, err := c.msg.Encode(); (err == nil) != c.ok {
				t.Fatalf("Encode() error = %v, want ok=%v", err, c.ok)
			}
		})
	}
}

func TestDecodeRejectsMalformed(t *testing.T) {
	cases := map[string][]byte{
		"empty":            nil,
		"oversized":        bytes.Repeat([]byte("a"), MaxDatagram+1),
		"not json":         []byte("probe"),
		"json array":       []byte("[]"),
		"wrong type":       []byte(`{"cadenza":1,"type":"probe","nonce":5}`),
		"unknown announce": []byte(`{"cadenza":1,"type":"announce","server_id":"s","name":"b","mode":"local","url":"http://h:1","version":"1","email":"a@b"}`),
		"extra junk":       []byte(`{"cadenza":1,"type":"probe","nonce":"bm9uY2U"} trailing`),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(data); err == nil {
				t.Fatalf("Decode accepted %q", data)
			}
		})
	}
}

func TestDecodeProbeIgnoresUnknownFields(t *testing.T) {
	data := []byte(`{"cadenza":1,"type":"probe","nonce":"bm9uY2U","future":true,"nested":{"x":1}}`)
	m, err := Decode(data)
	if err != nil || m.Type != TypeProbe || m.Nonce != "bm9uY2U" {
		t.Fatalf("probe with future fields = %+v, %v", m, err)
	}
	huge := append([]byte(`{"cadenza":1,"type":"probe","nonce":"bm9uY2U","extra":"`), bytes.Repeat([]byte("a"), MaxDatagram)...)
	huge = append(huge, []byte(`"}`)...)
	if _, err := Decode(huge); err == nil {
		t.Fatal("a future field must not escape the datagram size limit")
	}
}

func announceMessage(url string) Message {
	return Message{Cadenza: ProtocolVersion, Type: TypeAnnounce, ServerID: "srv_1", Name: "box",
		Mode: "local", URL: url, Version: "0.2.4"}
}
