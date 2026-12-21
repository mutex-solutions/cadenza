package updates

import (
	"context"
	"crypto/x509"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func commandEnv(t *testing.T, store Store, vars map[string]string) (Env, *strings.Builder) {
	t.Helper()
	out := &strings.Builder{}
	return Env{
		Getenv:    func(k string) string { return vars[k] },
		OpenStore: func(BucketConfig) (Store, error) { return store, nil },
		Stdout:    out,
	}, out
}

var bucketVars = map[string]string{
	"CADENZA_UPDATES_PUBLIC_URL":    testURL + "/",
	"CADENZA_UPDATES_S3_BUCKET":     "updates",
	"CADENZA_UPDATES_S3_ACCESS_KEY": "id",
	"CADENZA_UPDATES_S3_SECRET_KEY": "secret",
}

func writeTemp(t *testing.T, name string, body []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPublishAndRollbackCommands(t *testing.T) {
	k := newTestKey(t)
	keyPath, certPath := writeTemp(t, "key.pem", k.keyPEM), writeTemp(t, "cert.pem", k.certPEM)
	appConfig := writeTemp(t, "app.json", []byte(`{"name":"Cadenza","version":"1.0.0"}`))
	store := newMemStore()
	env, out := commandEnv(t, store, bucketVars)
	ctx := context.Background()
	err := Publish(ctx, []string{"--dist", writeExport(t), "--runtime", "1.0.0", "--platform", "android",
		"--key", keyPath, "--cert", certPath, "--message", "hello", "--app-config", appConfig}, env)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "published android update ") {
		t.Fatalf("output %q", out.String())
	}
	p, err := readPointer(ctx, store, "1.0.0", "android")
	if err != nil {
		t.Fatal(err)
	}
	_, m := readManifestDoc(t, store, "1.0.0", "android", p.UpdateID)
	if !strings.HasPrefix(m.LaunchAsset.URL, testURL+"/assets/") || m.Extra["expoClient"] == nil {
		t.Fatalf("manifest %+v", m)
	}
	if err := Rollback(ctx, []string{"--runtime", "1.0.0", "--platform", "android", "--key", keyPath, "--embedded"}, env); err != nil {
		t.Fatal(err)
	}
	if p, _ := readPointer(ctx, store, "1.0.0", "android"); p.Kind != PointerEmbedded {
		t.Fatalf("pointer %+v", p)
	}
}

func TestCommandsRefuseBadSetups(t *testing.T) {
	k := newTestKey(t)
	keyPath := writeTemp(t, "key.pem", k.keyPEM)
	noCodeSigning := writeTemp(t, "cert.pem", makeCert(t, k.key, x509.KeyUsageCertSign, nil))
	dist := writeExport(t)
	noURL := map[string]string{}
	for key, v := range bucketVars {
		if key != "CADENZA_UPDATES_PUBLIC_URL" {
			noURL[key] = v
		}
	}
	ctx := context.Background()
	cases := map[string]struct {
		vars map[string]string
		run  func(Env) error
	}{
		"publish without a key": {bucketVars, func(e Env) error { return Publish(ctx, []string{"--dist", dist, "--runtime", "1.0.0"}, e) }},
		"publish without a public URL": {noURL, func(e Env) error {
			return Publish(ctx, []string{"--dist", dist, "--runtime", "1.0.0", "--key", keyPath}, e)
		}},
		"publish without a bucket": {map[string]string{"CADENZA_UPDATES_PUBLIC_URL": testURL}, func(e Env) error {
			return Publish(ctx, []string{"--dist", dist, "--runtime", "1.0.0", "--key", keyPath}, e)
		}},
		"a certificate the app would reject": {bucketVars, func(e Env) error {
			return Publish(ctx, []string{"--dist", dist, "--runtime", "1.0.0", "--key", keyPath, "--cert", noCodeSigning}, e)
		}},
		"platform web": {bucketVars, func(e Env) error {
			return Publish(ctx, []string{"--dist", dist, "--runtime", "1.0.0", "--key", keyPath, "--platform", "web"}, e)
		}},
		"rollback with both --to and --embedded": {bucketVars, func(e Env) error {
			return Rollback(ctx, []string{"--runtime", "1.0.0", "--key", keyPath, "--embedded", "--to", "x"}, e)
		}},
		"rollback with neither": {bucketVars, func(e Env) error {
			return Rollback(ctx, []string{"--runtime", "1.0.0", "--key", keyPath}, e)
		}},
	}
	for name, tc := range cases {
		store := newMemStore()
		env, _ := commandEnv(t, store, tc.vars)
		if err := tc.run(env); err == nil || len(store.puts) != 0 {
			t.Errorf("%s: err %v, puts %v", name, err, store.puts)
		}
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	c, err := LoadConfig(func(k string) string { return bucketVars[k] })
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":8080" || c.Bucket.Region != "auto" || c.PublicURL != testURL {
		t.Fatalf("%+v", c)
	}
}
