package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// AppLinks says which phone apps may open this server's links (ADR-0013):
// Android App Links verify against /.well-known/assetlinks.json and iOS
// Universal Links and passkeys against /.well-known/apple-app-site-association.
// Both files are served only when configured, so a self-hosted server claims
// no app unless its owner says so.
type AppLinks struct {
	AndroidPackage      string   // e.g. dev.cadenza.app
	AndroidFingerprints []string // SHA-256 of the app signing certificates, AA:BB:… (Play App Signing key, upload key)
	AppleAppID          string   // team id and bundle id, e.g. ABCDE12345.dev.cadenza.app
}

// appLinkPaths are the paths that open the app: artifacts, public and shared
// pages, and sign-in returns. They match the app's own list (app.config.js).
var appLinkPaths = []string{"/a/*", "/p/*", "/s/*", "/app/*"}

var (
	fingerprintPattern = regexp.MustCompile(`^[0-9A-F]{2}(:[0-9A-F]{2}){31}$`)
	appleAppIDPattern  = regexp.MustCompile(`^[A-Z0-9]{10}\.[A-Za-z0-9.-]+$`)
	androidPkgPattern  = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*(\.[a-zA-Z][a-zA-Z0-9_]*)+$`)
)

// loadAppLinks reads CADENZA_ANDROID_PACKAGE, CADENZA_ANDROID_CERT_SHA256
// (comma separated) and CADENZA_APPLE_APP_ID.
func loadAppLinks(get func(k, def string) string) AppLinks {
	l := AppLinks{AndroidPackage: get("CADENZA_ANDROID_PACKAGE", "dev.cadenza.app"), AppleAppID: get("CADENZA_APPLE_APP_ID", "")}
	for _, f := range strings.Split(get("CADENZA_ANDROID_CERT_SHA256", ""), ",") {
		if f = strings.ToUpper(strings.TrimSpace(f)); f != "" {
			l.AndroidFingerprints = append(l.AndroidFingerprints, f)
		}
	}
	return l
}

func (l AppLinks) validate() error {
	if !androidPkgPattern.MatchString(l.AndroidPackage) {
		return fmt.Errorf("CADENZA_ANDROID_PACKAGE %q must be an Android package name such as dev.cadenza.app", l.AndroidPackage)
	}
	for _, f := range l.AndroidFingerprints {
		if !fingerprintPattern.MatchString(f) {
			return fmt.Errorf("CADENZA_ANDROID_CERT_SHA256 must list SHA-256 fingerprints like AB:CD:…, 32 pairs each (keytool -list -v shows them)")
		}
	}
	if l.AppleAppID != "" && !appleAppIDPattern.MatchString(l.AppleAppID) {
		return fmt.Errorf("CADENZA_APPLE_APP_ID %q must be the team id and bundle id, such as ABCDE12345.dev.cadenza.app", l.AppleAppID)
	}
	return nil
}

// register adds the two well-known files that are configured.
func (l AppLinks) register(mux *http.ServeMux) {
	if len(l.AndroidFingerprints) > 0 {
		mux.Handle("GET /.well-known/assetlinks.json", wellKnownJSON(l.assetLinks()))
	}
	if l.AppleAppID != "" {
		mux.Handle("GET /.well-known/apple-app-site-association", wellKnownJSON(l.appleSiteAssociation()))
	}
}

func (l AppLinks) assetLinks() any {
	type target struct {
		Namespace    string   `json:"namespace"`
		PackageName  string   `json:"package_name"`
		Fingerprints []string `json:"sha256_cert_fingerprints"`
	}
	type statement struct {
		Relation []string `json:"relation"`
		Target   target   `json:"target"`
	}
	return []statement{{
		Relation: []string{"delegate_permission/common.handle_all_urls", "delegate_permission/common.get_login_creds"},
		Target:   target{Namespace: "android_app", PackageName: l.AndroidPackage, Fingerprints: l.AndroidFingerprints},
	}}
}

func (l AppLinks) appleSiteAssociation() any {
	components := make([]map[string]string, 0, len(appLinkPaths))
	for _, p := range appLinkPaths {
		components = append(components, map[string]string{"/": p})
	}
	return map[string]any{
		"applinks":       map[string]any{"details": []any{map[string]any{"appIDs": []string{l.AppleAppID}, "components": components}}},
		"webcredentials": map[string]any{"apps": []string{l.AppleAppID}},
	}
}

// wellKnownJSON serves v as JSON, encoded once at start.
func wellKnownJSON(v any) http.Handler {
	body, err := json.Marshal(v)
	if err != nil {
		panic(err) // fixed shapes of strings: cannot fail; runs at startup only
	}
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(body)
	})
}
