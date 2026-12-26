package linksdomain

import "encoding/json"

// Apps names the phone apps allowed to open this server's links directly
// (App Links on Android, Universal Links on iOS).
type Apps struct {
	AndroidPackage string   // e.g. solutions.mutex.cadenza
	AndroidCerts   []string // SHA-256 fingerprints of the signing certificates, AA:BB:…
	AppleAppID     string   // <team id>.<bundle id>
}

// paths that open the app: every kind of canonical link.
var appPaths = []string{"/a/*", "/p/*", "/s/*", "/l/*"}

// AssetLinks is /.well-known/assetlinks.json, or nil when no Android app is
// configured. Besides opening links, it lets the app use this host's
// passkeys: served on the web app's host, which is the passkeys' relying
// party (also in split mode).
func (a Apps) AssetLinks() []byte {
	if a.AndroidPackage == "" || len(a.AndroidCerts) == 0 {
		return nil
	}
	type target struct {
		Namespace string   `json:"namespace"`
		Package   string   `json:"package_name"`
		Certs     []string `json:"sha256_cert_fingerprints"`
	}
	type statement struct {
		Relation []string `json:"relation"`
		Target   target   `json:"target"`
	}
	return mustJSON([]statement{{Relation: []string{"delegate_permission/common.handle_all_urls", "delegate_permission/common.get_login_creds"},
		Target: target{Namespace: "android_app", Package: a.AndroidPackage, Certs: a.AndroidCerts}}})
}

// AppleAppSiteAssociation is /.well-known/apple-app-site-association, or
// nil when no iOS app is configured. webcredentials lets the app use this
// host's passkeys and saved sign-ins (its webcredentials: domain).
func (a Apps) AppleAppSiteAssociation() []byte {
	if a.AppleAppID == "" {
		return nil
	}
	type component struct {
		Path string `json:"/"`
	}
	type detail struct {
		AppIDs     []string    `json:"appIDs"`
		Components []component `json:"components"`
	}
	d := detail{AppIDs: []string{a.AppleAppID}}
	for _, p := range appPaths {
		d.Components = append(d.Components, component{Path: p})
	}
	return mustJSON(map[string]any{"applinks": map[string]any{"details": []detail{d}},
		"webcredentials": map[string]any{"apps": []string{a.AppleAppID}}})
}

// mustJSON encodes values made only of strings and slices, which cannot fail.
func mustJSON(v any) []byte {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic("links: " + err.Error())
	}
	return append(b, '\n')
}
