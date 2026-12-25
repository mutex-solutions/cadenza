// These tests check what the signing jobs refuse and what they hand on.
package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A step that fails must say why and leave no file that looks signed. apksigner is a stand-in that stops half way.
func TestSignAndroidSaysWhyItRefuses(t *testing.T) {
	javaTools(t)
	dir := t.TempDir()
	bundle, damaged, apk := filepath.Join(dir, "in.aab"), filepath.Join(dir, "damaged.aab"), filepath.Join(dir, "in.apk")
	writeZip(t, bundle, map[string]string{"BundleConfig.pb": "config"})
	write(t, damaged, "no zip", 0o600)
	write(t, apk, "apk", 0o600)
	tools := filepath.Join(dir, "build-tools/37.0.0")
	if err := os.MkdirAll(tools, 0o750); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(tools, "apksigner"), "#!/bin/sh\nwhile [ \"$1\" != --out ]; do shift; done\necho half > \"$2\"\nexit 1\n", 0o700)
	key := append(uploadKey(t, "upload", "Upload"), "ANDROID_HOME="+dir)
	wrong := append(slices.Clone(key), "ANDROID_UPLOAD_KEY_PASSWORD=another")
	for _, c := range []struct {
		name, in, why string
		env           []string
	}{
		{"a wrong key password", bundle, "::error::jarsigner could not sign", wrong},
		{"a damaged bundle", damaged, "is damaged", key},
		{"an APK apksigner stops at", apk, "::error::apksigner could not sign", key},
	} {
		out := filepath.Join(dir, "signed"+filepath.Ext(c.in))
		text, err := runSigning(t, []string{"sh", "../../scripts/sign-android.sh", c.in, out}, c.env)
		if err == nil || !strings.Contains(text, c.why) {
			t.Errorf("%s must be refused with a reason; got %v and %q", c.name, err, text)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("%s must leave no file: %v", c.name, err)
		}
	}
}

// The debug key is public, so an app with it must never reach a phone: only the signing job takes the build's own file.
func TestOnlyTheSigningJobTakesTheUnsignedApp(t *testing.T) {
	for name, want := range map[string]struct{ unsigned, sign, signed, after string }{
		"android-release.yml":  {"cadenza-android-arm64", "sign-apk", "upload-key-apk", "sign"},
		"android-firebase.yml": {"unsigned-apk", "sign", "cadenza-android-arm64", "distribute"},
		"android-play.yml":     {"unsigned-aab", "sign", "cadenza-android-aab", "upload"},
		"ios-testflight.yml":   {"unsigned-archive", "sign", "cadenza-ios-ipa", "upload"},
	} {
		jobs := workflowJobs(t, name)
		takes := func(job, artifact string) bool {
			for _, step := range strings.Split(jobs[job], "\n      - ") {
				if strings.Contains(step, "actions/download-artifact@") && strings.Contains(step+"\n", "\n          name: "+artifact+"\n") {
					return true
				}
			}
			return false
		}
		for job := range jobs {
			if takes(job, want.unsigned) != (job == want.sign) {
				t.Errorf("%s: job %s: only %s may take %s", name, job, want.sign, want.unsigned)
			}
		}
		if !takes(want.after, want.signed) {
			t.Errorf("%s: %s must take the signed %s", name, want.after, want.signed)
		}
	}
}

// Without these the app is built and signed all the same, but notifications, links or sharing into it break.
func TestTheIPhoneBuildKeepsItsPermissions(t *testing.T) {
	requireAll(t, "ios-testflight.yml build", workflowJobs(t, "ios-testflight.yml")["build"],
		`"Set :aps-environment production" Cadenza/Cadenza.entitlements`,
		"NSPrivacyAccessedAPITypeReasons: string 1C8F.1",
		`--entitlements CadenzaShare/ShareExtension.entitlements "$app/PlugIns/CadenzaShare.appex"`,
		`--entitlements Cadenza/Cadenza.entitlements "$app"`)
}

// Without the file the app is built all the same but never gets a notification.
func TestAndroidBuildsTakeTheFirebaseFile(t *testing.T) {
	for name, job := range map[string]string{"android-play.yml": "build", "android-firebase.yml": "build", "android.yml": "apk"} {
		requireAll(t, name+" "+job, workflowJobs(t, name)[job], "\n          name: google-services\n",
			`echo "CADENZA_GOOGLE_SERVICES_FILE=$RUNNER_TEMP/google-services.json" >> "$GITHUB_ENV"`)
	}
	for name, job := range map[string]string{"android-play.yml": "prepare", "android-firebase.yml": "prepare", "android-release.yml": "preflight"} {
		requireAll(t, name+" "+job, workflowJobs(t, name)[job], "\n          name: google-services\n", "push: ${{ env.HAS_GOOGLE_SERVICES }}")
	}
	requireAll(t, "android-release.yml build", workflowJobs(t, "android-release.yml")["build"],
		"push: ${{ needs.preflight.outputs.push == 'true' }}")
}

func TestNothingIsSentOutTooEarly(t *testing.T) {
	requireAll(t, "deploy-relay.yml relay", workflowJobs(t, "deploy-relay.yml")["relay"], "\n    needs: test\n")
	requireAll(t, "ios-testflight.yml upload", workflowJobs(t, "ios-testflight.yml")["upload"],
		"needs.sign.result == 'success' && (github.event_name != 'workflow_dispatch' || inputs.upload)")
}
