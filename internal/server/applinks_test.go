package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testFingerprint = "14:6D:E9:83:C5:73:06:50:D8:EE:B9:95:2F:34:FC:64:16:A0:83:42:E6:1D:BE:A8:8A:04:96:B2:3F:CF:44:E5"

func loadLinks(t *testing.T, vars map[string]string) (AppLinks, error) {
	t.Helper()
	vars["CADENZA_DATA_DIR"] = t.TempDir()
	cfg, err := LoadConfig(env(vars))
	return cfg.Links, err
}

func serveLinks(l AppLinks, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	l.register(mux)
	mux.HandleFunc("/", http.NotFound)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestAppLinksAreOffByDefault(t *testing.T) {
	l, err := loadLinks(t, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/.well-known/assetlinks.json", "/.well-known/apple-app-site-association"} {
		if code := serveLinks(l, p).Code; code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404 when nothing is configured", p, code)
		}
	}
}

func TestAssetLinksNameThePackageAndFingerprints(t *testing.T) {
	l, err := loadLinks(t, map[string]string{"CADENZA_ANDROID_CERT_SHA256": strings.ToLower(testFingerprint) + ", " + testFingerprint})
	if err != nil {
		t.Fatal(err)
	}
	rec := serveLinks(l, "/.well-known/assetlinks.json")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	var got []struct {
		Relation []string `json:"relation"`
		Target   struct {
			Namespace    string   `json:"namespace"`
			PackageName  string   `json:"package_name"`
			Fingerprints []string `json:"sha256_cert_fingerprints"`
		} `json:"target"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Target.PackageName != "dev.cadenza.app" || got[0].Target.Namespace != "android_app" {
		t.Fatalf("statement: %+v", got)
	}
	if len(got[0].Target.Fingerprints) != 2 || got[0].Target.Fingerprints[0] != testFingerprint {
		t.Errorf("fingerprints are upper-cased and all kept: %v", got[0].Target.Fingerprints)
	}
	if got[0].Relation[0] != "delegate_permission/common.handle_all_urls" {
		t.Errorf("relation: %v", got[0].Relation)
	}
}

func TestAppleSiteAssociationListsTheAppPaths(t *testing.T) {
	l, err := loadLinks(t, map[string]string{"CADENZA_APPLE_APP_ID": "ABCDE12345.dev.cadenza.app"})
	if err != nil {
		t.Fatal(err)
	}
	rec := serveLinks(l, "/.well-known/apple-app-site-association")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`"appIDs":["ABCDE12345.dev.cadenza.app"]`, `{"/":"/a/*"}`, `{"/":"/app/*"}`, `"webcredentials":{"apps":["ABCDE12345.dev.cadenza.app"]}`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in %s", want, body)
		}
	}
}

func TestAppLinksRefuseBadSettings(t *testing.T) {
	for _, vars := range []map[string]string{
		{"CADENZA_ANDROID_CERT_SHA256": "14:6D"},
		{"CADENZA_ANDROID_CERT_SHA256": "not a fingerprint"},
		{"CADENZA_ANDROID_PACKAGE": "no dots"},
		{"CADENZA_APPLE_APP_ID": "dev.cadenza.app"},
	} {
		if _, err := loadLinks(t, vars); err == nil {
			t.Errorf("%v: accepted", vars)
		}
	}
}
