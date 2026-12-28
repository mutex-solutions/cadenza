package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net"
	"net/smtp"
	"strings"
	"testing"
)

func TestMakeFileByExtension(t *testing.T) {
	img, err := makeFile("shot-320x200.png", "")
	if err != nil {
		t.Fatal(err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(img))
	if err != nil || format != "png" || cfg.Width != 320 || cfg.Height != 200 {
		t.Errorf("png: %v %s %+v", err, format, cfg)
	}
	jpg, _ := makeFile("photo-64x48.jpg", "")
	if cfg, format, err := image.DecodeConfig(bytes.NewReader(jpg)); err != nil || format != "jpeg" || cfg.Width != 64 {
		t.Errorf("jpg: %v %s %+v", err, format, cfg)
	}
}

func TestMakeDocumentsAndOthers(t *testing.T) {
	pdf, _ := makeFile("guide-4p.pdf", "")
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) || !bytes.Contains(pdf, []byte("/Count 4")) || !bytes.HasSuffix(pdf, []byte("%%EOF\n")) {
		t.Errorf("pdf: %q", pdf[:20])
	}
	for _, name := range []string{"a.docx", "b.xlsx", "c.zip"} {
		b, _ := makeFile(name, "")
		if _, err := zip.NewReader(bytes.NewReader(b), int64(len(b))); err != nil {
			t.Errorf("%s is not a zip: %v", name, err)
		}
	}
	if mp4, _ := makeFile("x.mp4", ""); len(mp4) != len(sampleMP4) || len(mp4) == 0 {
		t.Error("mp4 is not the sample clip")
	}
	for _, name := range []string{"a.html", "a.csv", "a.json", "a.txt", "a.md", "a.log"} {
		if b, err := makeFile(name, ""); err != nil || len(b) == 0 {
			t.Errorf("%s: %v (%d bytes)", name, err, len(b))
		}
	}
}

func TestDashboardLinks(t *testing.T) {
	page := htmlPage("orders-dashboard")
	for _, want := range []string{`href="#countries"`, `id="countries"`, `href="#summary"`, `id="summary"`, `href="https://example.org/"`, `id="count"`, `:target .here`} {
		if !strings.Contains(page, want) {
			t.Errorf("dashboard lacks %s", want)
		}
	}
}

func TestMakeFileIsStablePerSalt(t *testing.T) {
	a, _ := makeFile("same.csv", "")
	b, _ := makeFile("same.csv", "")
	if !bytes.Equal(a, b) {
		t.Error("the same name made different files")
	}
	for _, name := range []string{"x.png", "x.pdf", "x.csv", "x.html", "x.zip", "x.txt", "x.mp4"} {
		a, _ := makeFile(name, "s1")
		b, _ := makeFile(name, "s2")
		if bytes.Equal(a, b) {
			t.Errorf("%s is the same for two sessions", name)
		}
	}
}

func TestContentTypes(t *testing.T) {
	for name, want := range map[string]string{"a.png": "image/png", "a.jpg": "image/jpeg", "a.pdf": "application/pdf",
		"a.html": "text/html", "a.mp4": "video/mp4", "a.docx": "application/octet-stream", "a.csv": "application/octet-stream"} {
		if got := contentType(name); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	ref := fileRef("a.pdf", []byte("x"))
	if ref.Size != 1 || ref.Type != "application/pdf" || len(ref.SHA256) != 64 || ref.Validate() != nil {
		t.Errorf("ref %+v: %v", ref, ref.Validate())
	}
}

// The sink speaks enough SMTP for Go's client and finds the code in the body, once.
func TestSMTPSinkCatchesCodes(t *testing.T) {
	sink, err := startSMTPSink("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer sink.close()
	addr := strings.TrimPrefix(sink.url(), "smtp://")
	msg := "Message-ID: <123456@x>\r\nSubject: Sign in\r\n\r\nYour code is 482913.\r\n"
	if err := smtp.SendMail(addr, nil, "cadenza@x.test", []string{"Mai@Example.com"}, []byte(msg)); err != nil {
		t.Fatal(err)
	}
	code, err := sink.codeFor(context.Background(), "mai@example.com")
	if err != nil || code != "482913" {
		t.Errorf("code %q, %v", code, err)
	}
	if sink.latestCode("mai@example.com") != "" {
		t.Error("the same code came back twice")
	}
}

func TestSMTPSinkDotStuffing(t *testing.T) {
	sink, err := startSMTPSink("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer sink.close()
	c, err := net.Dial("tcp", strings.TrimPrefix(sink.url(), "smtp://"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := bufio.NewReader(c)
	for _, line := range []string{"HELO x", "RCPT TO:<a@b.c>", "DATA", "\r\n..dot 111222\r\n.", "QUIT"} {
		_, _ = fmt.Fprintf(c, "%s\r\n", line)
		if line != "\r\n..dot 111222\r\n." {
			_, _ = r.ReadString('\n')
		}
	}
	_, _ = r.ReadString('\n')
	if got := sink.latestCode("a@b.c"); got != "111222" {
		t.Errorf("code %q", got)
	}
}
