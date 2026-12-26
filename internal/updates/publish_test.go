package updates

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const testURL = "https://updates.example.com"

var (
	bundleIOS     = []byte("ios hermes bytecode")
	bundleAndroid = []byte("android hermes bytecode")
	iconPNG       = []byte("\x89PNG icon")
	fontTTF       = []byte("ttf font")
	sourceMap     = []byte(`{"version":3}`)
)

// writeExport writes a folder like `npx expo export` makes for both
// platforms: an asset's file name is Metro's hash of it. Android's icon is
// listed twice, and once more under another name.
func writeExport(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string][]byte{
		"_expo/static/js/ios/entry-1.hbc":     bundleIOS,
		"_expo/static/js/android/entry-2.hbc": bundleAndroid,
		"assets/aaa":                          iconPNG,
		"assets/bbb":                          fontTTF,
		"assets/ccc":                          iconPNG,
		// Made by --source-maps, and not named in metadata.json.
		"_expo/static/js/ios/entry-1.hbc.map":     sourceMap,
		"_expo/static/js/android/entry-2.hbc.map": sourceMap,
	}
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	meta := `{"version":0,"bundler":"metro","fileMetadata":{
	  "ios":{"bundle":"_expo/static/js/ios/entry-1.hbc","assets":[{"path":"assets/aaa","ext":"png"},{"path":"assets/bbb","ext":"ttf"}]},
	  "android":{"bundle":"_expo/static/js/android/entry-2.hbc","assets":[{"path":"assets/aaa","ext":"png"},{"path":"assets/aaa","ext":"png"},{"path":"assets/ccc","ext":"png"},{"path":"assets/bbb","ext":"ttf"}]}}}`
	if err := os.WriteFile(filepath.Join(dir, "metadata.json"), []byte(meta), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func newTestPublisher(t *testing.T, store Store, at time.Time) *Publisher {
	return &Publisher{Store: store, Signer: newTestKey(t).signer(t), PublicURL: testURL, Now: func() time.Time { return at }}
}

func sha(b []byte) (string, string) {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), base64.RawURLEncoding.EncodeToString(sum[:])
}

func readManifestDoc(t *testing.T, s *memStore, runtime, platform, id string) (Signed, Manifest) {
	t.Helper()
	var doc Signed
	if err := json.Unmarshal(s.objects[updateKey(runtime, platform, id)], &doc); err != nil {
		t.Fatal(err)
	}
	var m Manifest
	if err := json.Unmarshal([]byte(doc.Body), &m); err != nil {
		t.Fatal(err)
	}
	return doc, m
}

func TestPublishBuildsSignedManifests(t *testing.T) {
	store := newMemStore()
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	out, err := newTestPublisher(t, store, at).Publish(context.Background(), PublishInput{
		Dist: writeExport(t), Runtime: "0.2.10", Platforms: []string{"ios", "android"},
		Message: "fix a typo", AppConfig: map[string]any{"name": "Cadenza"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Platform != "ios" || out[1].Platform != "android" {
		t.Fatalf("published %+v", out)
	}
	doc, m := readManifestDoc(t, store, "0.2.10", "android", out[1].UpdateID)
	newTestKey(t).verify(t, doc.Signature, []byte(doc.Body))
	if m.ID != out[1].UpdateID || !updateIDPattern.MatchString(m.ID) || m.RuntimeVersion != "0.2.10" || m.CreatedAt != "2026-12-21T10:00:00.000Z" {
		t.Fatalf("manifest header %+v", m)
	}
	checkAndroidAssets(t, store, m)
	p, err := readPointer(context.Background(), store, "0.2.10", "ios")
	if err != nil || p.Kind != PointerUpdate || p.UpdateID != out[0].UpdateID {
		t.Fatalf("ios pointer %+v, %v", p, err)
	}
	newTestKey(t).verify(t, p.NoUpdate.Signature, []byte(p.NoUpdate.Body))
	if p.NoUpdate.Body != `{"type":"noUpdateAvailable"}` {
		t.Fatalf("noUpdate directive %s", p.NoUpdate.Body)
	}
}

// checkAndroidAssets checks the Android manifest of writeExport's export:
// assets are keyed by Metro's name, while their files are stored, served and
// checked by their SHA-256.
func checkAndroidAssets(t *testing.T, store *memStore, m Manifest) {
	t.Helper()
	key, hash := sha(bundleAndroid)
	want := Asset{Hash: hash, Key: key, ContentType: "application/javascript", URL: testURL + "/assets/" + key}
	if m.LaunchAsset != want {
		t.Fatalf("launch asset %+v, want %+v", m.LaunchAsset, want)
	}
	iconKey, iconHash := sha(iconPNG)
	fontKey, fontHash := sha(fontTTF)
	icon := Asset{Hash: iconHash, Key: "aaa", ContentType: "image/png", FileExtension: ".png", URL: testURL + "/assets/" + iconKey}
	sameIcon := icon
	sameIcon.Key = "ccc"
	font := Asset{Hash: fontHash, Key: "bbb", ContentType: "font/ttf", FileExtension: ".ttf", URL: testURL + "/assets/" + fontKey}
	if !slices.Equal(m.Assets, []Asset{icon, sameIcon, font}) {
		t.Fatalf("assets %+v (each of Metro's names must be listed once)", m.Assets)
	}
	if m.Extra["message"] != "fix a typo" || m.Extra["expoClient"].(map[string]any)["name"] != "Cadenza" || m.Metadata[MetadataPlatform] != "android" {
		t.Fatalf("extra %+v metadata %+v", m.Extra, m.Metadata)
	}
	if string(store.objects["assets/"+iconKey]) != string(iconPNG) || store.types["assets/"+iconKey] != "image/png" ||
		store.types["assets/"+key] != "application/javascript" {
		t.Fatal("assets are not stored under their sha256 with their content type")
	}
}

func TestPublishLeavesSourceMapsOut(t *testing.T) {
	store := newMemStore()
	if _, err := newTestPublisher(t, store, time.Now()).Publish(context.Background(), PublishInput{
		Dist: writeExport(t), Runtime: "0.3.7", Platforms: []string{"ios", "android"},
	}); err != nil {
		t.Fatal(err)
	}
	for key, body := range store.objects {
		if string(body) == string(sourceMap) || strings.Contains(string(body), ".map") {
			t.Errorf("%s carries a source map: %s", key, body)
		}
	}
}

func TestPublishWritesAssetsThenManifestsThenPointers(t *testing.T) {
	store := newMemStore()
	if _, err := newTestPublisher(t, store, time.Now()).Publish(context.Background(), PublishInput{
		Dist: writeExport(t), Runtime: "1.0.0", Platforms: []string{"ios", "android"},
	}); err != nil {
		t.Fatal(err)
	}
	stage := func(key string) int {
		switch {
		case strings.HasPrefix(key, "assets/"):
			return 0
		case strings.HasPrefix(key, "updates/"):
			return 1
		}
		return 2
	}
	// 2 bundles + icon + font, each uploaded once; 2 manifests; 2 pointers.
	if len(store.puts) != 8 {
		t.Fatalf("puts %v", store.puts)
	}
	for i := 1; i < len(store.puts); i++ {
		if stage(store.puts[i]) < stage(store.puts[i-1]) {
			t.Fatalf("write order %v: assets, then manifests, then pointers", store.puts)
		}
	}
	// A second publish uploads no asset again.
	store.puts = nil
	if _, err := newTestPublisher(t, store, time.Now()).Publish(context.Background(), PublishInput{
		Dist: writeExport(t), Runtime: "1.0.0", Platforms: []string{"ios"},
	}); err != nil {
		t.Fatal(err)
	}
	for _, k := range store.puts {
		if strings.HasPrefix(k, "assets/") {
			t.Fatalf("asset %s uploaded twice", k)
		}
	}
}

func TestPublishRejectsBadInput(t *testing.T) {
	dist := writeExport(t)
	for name, in := range map[string]PublishInput{
		"runtime with a slash": {Dist: dist, Runtime: "../x", Platforms: []string{"ios"}},
		"unknown platform":     {Dist: dist, Runtime: "1.0.0", Platforms: []string{"web"}},
		"not an export":        {Dist: t.TempDir(), Runtime: "1.0.0", Platforms: []string{"ios"}},
	} {
		store := newMemStore()
		if _, err := newTestPublisher(t, store, time.Now()).Publish(context.Background(), in); err == nil || len(store.puts) != 0 {
			t.Errorf("%s: err %v, puts %v", name, err, store.puts)
		}
	}
	// Asset URLs are https: the app downloads update code from them.
	plain := newTestPublisher(t, newMemStore(), time.Now())
	plain.PublicURL = "http://updates.example.com"
	if _, err := plain.Publish(context.Background(), PublishInput{Dist: dist, Runtime: "1.0.0", Platforms: []string{"ios"}}); err == nil {
		t.Fatal("an http asset URL was published")
	}
	// A path in metadata.json cannot leave the export folder.
	bad := writeExport(t)
	meta := `{"fileMetadata":{"ios":{"bundle":"../../etc/passwd","assets":[]}}}`
	if err := os.WriteFile(filepath.Join(bad, "metadata.json"), []byte(meta), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := newTestPublisher(t, newMemStore(), time.Now()).Publish(context.Background(),
		PublishInput{Dist: bad, Runtime: "1.0.0", Platforms: []string{"ios"}}); err == nil {
		t.Fatal("a bundle path outside the export was read")
	}
}

func TestRollbackToAnEarlierUpdateRepublishesIt(t *testing.T) {
	store := newMemStore()
	ctx := context.Background()
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	first, err := newTestPublisher(t, store, t0).Publish(ctx, PublishInput{Dist: writeExport(t), Runtime: "1.0.0", Platforms: []string{"android"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newTestPublisher(t, store, t0.Add(time.Hour)).Publish(ctx, PublishInput{Dist: writeExport(t), Runtime: "1.0.0", Platforms: []string{"android"}}); err != nil {
		t.Fatal(err)
	}
	out, err := newTestPublisher(t, store, t0.Add(2*time.Hour)).Rollback(ctx, RollbackInput{Runtime: "1.0.0", Platforms: []string{"android"}, ToID: first[0].UpdateID})
	if err != nil {
		t.Fatal(err)
	}
	p, err := readPointer(ctx, store, "1.0.0", "android")
	if err != nil || p.UpdateID != out[0].UpdateID || p.UpdateID == first[0].UpdateID {
		t.Fatalf("pointer %+v, %v", p, err)
	}
	doc, m := readManifestDoc(t, store, "1.0.0", "android", p.UpdateID)
	newTestKey(t).verify(t, doc.Signature, []byte(doc.Body))
	_, old := readManifestDoc(t, store, "1.0.0", "android", first[0].UpdateID)
	if m.CreatedAt != "2026-12-01T02:00:00.000Z" || m.LaunchAsset != old.LaunchAsset || m.Extra["republishedFrom"] != first[0].UpdateID ||
		m.Metadata[MetadataPlatform] != "android" {
		t.Fatalf("republished manifest %+v", m)
	}
	if _, err := newTestPublisher(t, store, t0).Rollback(ctx, RollbackInput{Runtime: "1.0.0", Platforms: []string{"android"},
		ToID: "00000000-0000-4000-8000-000000000000"}); err == nil {
		t.Fatal("rolled back to an update that does not exist")
	}
	// An id is one platform's: with both named, neither may move.
	if _, err := newTestPublisher(t, store, t0.Add(3*time.Hour)).Rollback(ctx, RollbackInput{Runtime: "1.0.0",
		Platforms: []string{"android", "ios"}, ToID: first[0].UpdateID}); err == nil {
		t.Fatal("rolled both platforms back to one platform's update")
	}
	if after, err := readPointer(ctx, store, "1.0.0", "android"); err != nil || after != p {
		t.Fatalf("the refused rollback moved the pointer: %+v, %v", after, err)
	}
}

func TestRollbackToEmbedded(t *testing.T) {
	store := newMemStore()
	at := time.Date(2026, 12, 21, 12, 30, 0, 0, time.UTC)
	if _, err := newTestPublisher(t, store, at).Rollback(context.Background(), RollbackInput{Runtime: "1.0.0", Platforms: []string{"ios", "android"}}); err != nil {
		t.Fatal(err)
	}
	for _, platform := range []string{"ios", "android"} {
		p, err := readPointer(context.Background(), store, "1.0.0", platform)
		if err != nil || p.Kind != PointerEmbedded {
			t.Fatalf("%s pointer %+v, %v", platform, p, err)
		}
		newTestKey(t).verify(t, p.Rollback.Signature, []byte(p.Rollback.Body))
		if p.Rollback.Body != `{"type":"rollBackToEmbedded","parameters":{"commitTime":"2026-12-21T12:30:00.000Z"}}` {
			t.Fatalf("directive %s", p.Rollback.Body)
		}
	}
}

func TestCheckCertificate(t *testing.T) {
	k := newTestKey(t)
	s := k.signer(t)
	if err := s.CheckCertificate(k.certPEM); err != nil {
		t.Fatalf("the matching code-signing certificate: %v", err)
	}
	if err := s.CheckCertificate(makeCert(t, k.key, x509.KeyUsageCertSign, nil)); err == nil || !strings.Contains(err.Error(), "Code Signing") {
		t.Fatalf("a certificate without code signing usage: %v", err)
	}
	other, err := rsa.GenerateKey(rand.Reader, 1024) // #nosec G403 -- a throwaway key, small to keep the test fast
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CheckCertificate(makeCert(t, other, x509.KeyUsageDigitalSignature, []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning})); err == nil {
		t.Fatal("a certificate for another key passed")
	}
	if _, err := ParseSigner(k.certPEM); err == nil {
		t.Fatal("a certificate was taken as a key")
	}
}

// A key pasted into a password manager loses its line breaks; it still loads.
func TestParseSignerAcceptsAKeyOnOneLine(t *testing.T) {
	k := newTestKey(t)
	for _, in := range []string{
		strings.ReplaceAll(string(k.keyPEM), "\n", ""),
		strings.ReplaceAll(strings.TrimSpace(string(k.keyPEM)), "\n", " "),
	} {
		s, err := ParseSigner([]byte(in))
		if err != nil {
			t.Fatalf("one-line key: %v", err)
		}
		if err := s.CheckCertificate(k.certPEM); err != nil {
			t.Fatalf("one-line key against its certificate: %v", err)
		}
	}
	if _, err := ParseSigner([]byte("-----BEGIN PRIVATE KEY-----bm90IGEga2V5-----END PRIVATE KEY-----")); err == nil {
		t.Fatal("garbage on one line was taken as a key")
	}
}
