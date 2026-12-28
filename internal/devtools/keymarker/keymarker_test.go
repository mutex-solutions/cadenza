package keymarker

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

const key = "npm_MADEUP+key/that=opens0nothing0at0all"

func marker(t testing.TB) Marker {
	t.Helper()
	m, err := New(key)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func packed(t testing.TB, content string) (zipped, tarred, gzipped string) {
	t.Helper()
	var z, r, g bytes.Buffer
	zw := zip.NewWriter(&z)
	w, err := zw.Create("inside")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(content))
	_ = zw.Close()
	tw := tar.NewWriter(&r)
	if err := tw.WriteHeader(&tar.Header{Name: "inside", Size: int64(len(content)), Mode: 0o600, Format: tar.FormatPAX}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write([]byte(content))
	_ = tw.Close()
	gw := gzip.NewWriter(&g)
	_, _ = gw.Write([]byte(content))
	_ = gw.Close()
	return z.String(), r.String(), g.String()
}

func TestTheKeyIsFoundInEveryForm(t *testing.T) {
	var little, big, back []byte
	for _, u := range utf16.Encode([]rune(key)) {
		little, big = binary.LittleEndian.AppendUint16(little, u), binary.BigEndian.AppendUint16(big, u)
	}
	for _, b := range []byte(key) {
		back = append([]byte{b}, back...)
	}
	z, r, g := packed(t, "a "+key)
	_, _, again := packed(t, g)
	for how, text := range map[string]string{
		"plain": "x" + key + "y", "the first half": key[:len(key)/2], "the second half": key[len(key)/2:],
		"base64 at 0": base64.StdEncoding.EncodeToString([]byte(key + "tail")), "base64 at 1": base64.StdEncoding.EncodeToString([]byte("a" + key)),
		"base64 at 2": base64.URLEncoding.EncodeToString([]byte("ab" + key + "z")), "hex": hex.EncodeToString([]byte(key)),
		"large hex": strings.ToUpper(hex.EncodeToString([]byte(key))), "an address": "?t=" + url.QueryEscape(key), "UTF-16": string(little),
		"UTF-16, large half first": "x" + string(big[:len(big)/2]), "backwards": string(back),
		"zip": z, "tar": r, "gzip": g, "gzip twice": again,
	} {
		found, err := marker(t).In("it", []byte(text))
		if err != nil || len(found) == 0 {
			t.Errorf("%s: %q, %v", how, found, err)
		}
		if strings.Contains(strings.Join(found, " "), key[:len(key)/2]) {
			t.Errorf("%s: what is said has the key in it", how)
		}
	}
}

func TestWhatIsNotTheKeyIsNotFound(t *testing.T) {
	z, r, g := packed(t, "npm_ANOTHER+key/that=opens0nothing")
	for _, text := range []string{"", "npm_MADEUP", z, r, g, "\x1f\x8b\x08", "PK\x03"} {
		if found, err := marker(t).In("it", []byte(text)); err != nil || len(found) != 0 {
			t.Errorf("%.20q: %q, %v", text, found, err)
		}
	}
}

// What can't be looked through whole is no clean place.
func TestABrokenArchiveIsAnError(t *testing.T) {
	z, r, g := packed(t, strings.Repeat("a long text ", 100))
	for _, text := range []string{z[:len(z)-30], r[:700], g[:len(g)-9]} {
		if _, err := marker(t).In("it", []byte(text)); err == nil {
			t.Errorf("%.10q: no error", text)
		}
	}
	deep := "x"
	for range deepest + 1 {
		_, _, deep = packed(t, deep)
	}
	if _, err := marker(t).In("it", []byte(deep)); err == nil {
		t.Error("archives without an end: no error")
	}
}

func TestEveryFileBelowAFolderIsRead(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{"a/b/log": "then " + key, "a/clean": "nothing", "c-" + key[:20]: ""} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	found, read, err := marker(t).Files(dir)
	if err != nil || read != 3 || len(found) != 2 {
		t.Errorf("%d read, %d found, %v", read, len(found), err)
	}
	if _, _, err := marker(t).Files(filepath.Join(dir, "none")); err == nil {
		t.Error("a folder that isn't there is no clean place")
	}
}

func TestAShortKeyIsRefused(t *testing.T) {
	if _, err := New("npm_short"); err == nil {
		t.Error("half of it would turn up by chance")
	}
}

// Whatever surrounds the key, it is found, and nothing makes the search panic.
func FuzzIn(f *testing.F) {
	z, r, g := packed(f, "a "+key)
	for _, s := range []string{"", z, r, g, "PK\x03\x04", "\x1f\x8b\x08"} {
		f.Add([]byte(s), []byte("z"))
	}
	m := marker(f)
	f.Fuzz(func(t *testing.T, before, after []byte) {
		if len(before)+len(after) > 1<<16 {
			t.Skip()
		}
		if found, _ := m.In("it", append(append(bytes.Clone(before), key...), after...)); len(found) == 0 {
			t.Error("the key is not found")
		}
		_, _ = m.In("it", append(bytes.Clone(before), after...))
	})
}
