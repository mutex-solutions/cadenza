// These tests check that the phone apps are built apart from the keys they are
// signed and uploaded with, and run the scripts that sign them.
package app

import (
	"archive/zip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestPackagesRunWithoutKeys(t *testing.T) {
	files, err := filepath.Glob("../../.github/workflows/*.yml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows: %v", err)
	}
	builds := append([]string{"gradlew", "expo prebuild", "xcodebuild "}, runsPackages...)
	for _, file := range files {
		name := filepath.Base(file)
		// What a workflow sets above its jobs, every job can read.
		above, _, _ := strings.Cut(readWorkflow(t, name), "\njobs:\n")
		requireNone(t, name+" above the jobs", above, "secrets.")
		for job, text := range workflowJobs(t, name) {
			// A locked tool that uploads needs its key: TestToolsAreLocked.
			text = strings.ReplaceAll(text, "npm ci --ignore-scripts", "")
			if slices.ContainsFunc(builds, func(b string) bool { return strings.Contains(text, b) }) {
				requireNone(t, name+" "+job, strings.ReplaceAll(text, "secrets.GITHUB_TOKEN", ""),
					"secrets.", "\n    environment:", "id-token: write")
			}
			requireNone(t, name+" "+job, text, "secrets: inherit", "toJSON(secrets)")
		}
	}
}

// Each key of the phone apps is given to one job. The first job of a workflow only asks whether it is set.
func TestEveryPhoneKeyHasOneJob(t *testing.T) {
	const android, apple = "ANDROID_UPLOAD_KEYSTORE_BASE64", "IOS_DIST_P12_BASE64"
	want := map[string]map[string]string{
		"android-release.yml":  {android: "sign-apk"},
		"android-firebase.yml": {android: "sign", "GCP_SERVICE_ACCOUNT": "distribute"},
		"android-play.yml":     {android: "sign", "GCP_SERVICE_ACCOUNT": "upload"},
		"ios-testflight.yml":   {apple: "sign", "ASC_KEY_P8_BASE64": "upload"},
		"phone-release.yml":    {"ASC_KEY_P8_BASE64": "submit"},
	}
	for name, keys := range want {
		jobs := workflowJobs(t, name)
		for key, owner := range keys {
			for job, text := range jobs {
				given := regexp.MustCompile(`: \$\{\{ secrets\.` + key + ` \}\}`).MatchString(text)
				if given != (job == owner) {
					t.Errorf("%s: %s is given to %s: %v; it belongs to %s alone", name, key, job, given, owner)
				}
			}
			if key == android || key == apple {
				requireNone(t, name+" "+owner, jobs[owner], append([]string{"setup-node", "setup-ruby", "pnpm", "npm ", "bundle ",
					"gradlew", "cache", "ref:", "id-token: write"}, runsPackages...)...)
			}
		}
	}
}

// Every release build of the Android app leaves the names of functions out (client/apps/mobile/metro/functionNames.js).
// Nothing in the native project says so: each build passes the flag's file.
func TestAndroidBuildsLeaveFunctionNamesOut(t *testing.T) {
	const flag = "./gradlew --init-script ../metro/function-names.gradle "
	builds := regexp.MustCompile(`(?m)\./gradlew\b.*\b(?:assemble|bundle)Release\b`)
	texts := map[string]string{}
	for _, pattern := range []string{".github/workflows/*.yml", "scripts/*.sh", "scripts/*/*.sh", "CONTRIBUTING.md", "client/apps/mobile/README.md"} {
		files, err := filepath.Glob("../../" + pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("no files for %s: %v", pattern, err)
		}
		for _, file := range files {
			body, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			texts[filepath.Base(file)] = string(body)
		}
	}
	for name, text := range texts {
		for _, build := range builds.FindAllString(text, -1) {
			if !strings.HasPrefix(build, flag) {
				t.Errorf("%s builds the app without %q: %s", name, strings.TrimSpace(flag), build)
			}
		}
	}
	for _, name := range []string{"android.yml", "android-e2e.yml", "android-firebase.yml", "android-play.yml", "android.sh"} {
		if !builds.MatchString(texts[name]) {
			t.Errorf("%s has no release build this test can read", name)
		}
	}
	requireAll(t, "android.yml", texts["android.yml"], "grep -c -a -F function-name-stripped")
}

// An update over the air is as small as the installed app's code only with --source-maps: without a map asked for, Hermes
// keeps what the map would say inside the code, about 1 MB. The maps are deleted before anything leaves the job.
func TestUpdateExportsAreAsSmallAsTheInstalledApp(t *testing.T) {
	export := workflowJobs(t, "ota.yml")["export"]
	exports := regexp.MustCompile(`(?m)^.*npx expo export.*$`)
	guide, err := os.ReadFile("../../docs/maintainers/ota-updates.md")
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"ota.yml": export, "ota-updates.md": string(guide)} {
		found := 0
		for _, line := range exports.FindAllString(text, -1) {
			if !strings.Contains(line, "--output-dir") {
				continue // a sentence about it, not the command
			}
			found++
			if !strings.Contains(line, " --source-maps ") {
				t.Errorf("%s exports without --source-maps: %s", name, strings.TrimSpace(line))
			}
		}
		if found == 0 {
			t.Errorf("%s has no export this test can read", name)
		}
	}
	remove := strings.Index(export, `find "$RUNNER_TEMP/update/dist" -name '*.map' -delete`)
	upload := strings.Index(export, "actions/upload-artifact@")
	if remove < 0 || upload < 0 || remove > upload || remove < strings.Index(export, "npx expo export") {
		t.Error("ota.yml must delete the source maps after the export and before it uploads the folder")
	}
}

// A signed build must not take anything from a cache another job wrote.
func TestStoreBuildsUseNoCache(t *testing.T) {
	for _, name := range []string{"android-firebase.yml", "android-play.yml", "ios-testflight.yml", "phone-release.yml"} {
		for job, text := range workflowJobs(t, name) {
			requireNone(t, name+" "+job, text, "cache: pnpm", "actions/cache", "bundler-cache: true")
		}
	}
}

func TestJobsWithKeysInstallNothingUnlocked(t *testing.T) {
	files, err := filepath.Glob("../../.github/workflows/*.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		name := filepath.Base(file)
		for job, text := range workflowJobs(t, name) {
			if strings.Contains(text, "\n    environment:") {
				requireNone(t, name+" "+job, text, "npx --yes", "npx -y", " npm install")
			}
		}
	}
}

func TestToolsAreLocked(t *testing.T) {
	folders, err := filepath.Glob("../../.github/tools/*")
	if err != nil || len(folders) == 0 {
		t.Fatalf("no tools: %v", err)
	}
	type pkg struct {
		Dependencies map[string]string `json:"dependencies"`
		Version      string            `json:"version"`
		Resolved     string            `json:"resolved"`
		Integrity    string            `json:"integrity"`
	}
	read := func(path string, into any) {
		body, err := os.ReadFile(path)
		if err == nil {
			err = json.Unmarshal(body, into)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, folder := range folders {
		var manifest pkg
		var lock struct {
			Packages map[string]pkg `json:"packages"`
		}
		read(filepath.Join(folder, "package.json"), &manifest)
		read(filepath.Join(folder, "package-lock.json"), &lock)
		tool := filepath.Base(folder)
		if len(manifest.Dependencies) != 1 || manifest.Dependencies[tool] != lock.Packages["node_modules/"+tool].Version ||
			!maps.Equal(manifest.Dependencies, lock.Packages[""].Dependencies) {
			t.Errorf("%s: package.json must name one exact version, the one in package-lock.json", tool)
		}
		for path, p := range lock.Packages {
			if path != "" && (!strings.HasPrefix(p.Resolved, "https://registry.npmjs.org/") || !strings.HasPrefix(p.Integrity, "sha512-")) {
				t.Errorf("%s: %s has no address and checksum in the lock file", tool, path)
			}
		}
	}
}

// The upload jobs get the version from another job, so the step must hand it over.
func TestAndroidVersionReachesTheOtherJobs(t *testing.T) {
	for _, name := range []string{"android-firebase.yml", "android-play.yml"} {
		out := filepath.Join(t.TempDir(), "out")
		_, err := runStep(t, name, "prepare", "Version for this build", nil,
			"RELEASE_TAG=v1.2.3", "GITHUB_RUN_NUMBER=7", "GITHUB_OUTPUT="+out)
		got, readErr := os.ReadFile(out)
		if err != nil || readErr != nil || string(got) != "code=1000007\nname=1.2.3\n" {
			t.Errorf("%s: got %q, %v, %v", name, got, err, readErr)
		}
	}
}

func runSigning(t *testing.T, args, env []string) (string, error) {
	t.Helper()
	cmd := exec.Command(args[0], args[1:]...) //nolint:gosec // the commands are the ones written in these tests
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		part, err := w.Create(name)
		if err == nil {
			_, err = part.Write([]byte(files[name]))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// javaTools skips a machine without a JDK. GitHub's runners have one, so there a missing one fails.
func javaTools(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the release runs on Linux")
	}
	for _, tool := range []string{"keytool", "jarsigner", "zip"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("GITHUB_ACTIONS") == "true" {
				t.Fatal(err)
			}
			t.Skip(err)
		}
	}
}

// uploadKey makes a keystore and returns the settings that name it.
func uploadKey(t *testing.T, alias, owner string) []string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "key.jks")
	if out, err := runSigning(t, []string{"keytool", "-genkeypair", "-keystore", path, "-alias", alias, "-keyalg", "RSA",
		"-keysize", "2048", "-dname", "CN=" + owner, "-storepass", "made-up", "-storetype", "PKCS12"}, nil); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return []string{"ANDROID_UPLOAD_KEYSTORE_BASE64=" + base64.StdEncoding.EncodeToString(body), "ANDROID_UPLOAD_KEYSTORE_PASSWORD=made-up",
		"ANDROID_UPLOAD_KEY_ALIAS=" + alias, "ANDROID_UPLOAD_KEY_PASSWORD=made-up"}
}

// The bundle is signed twice with real keys, under two names as after a build: under one name the second signature
// would replace the first by itself. Google Play refuses a bundle that carries two.
func TestSignAndroidLeavesOnlyTheUploadKey(t *testing.T) {
	javaTools(t)
	const script = "../../scripts/sign-android.sh"
	dir := t.TempDir()
	upload := uploadKey(t, "upload", "Upload")
	built, first, second := filepath.Join(dir, "a.aab"), filepath.Join(dir, "b.aab"), filepath.Join(dir, "c.aab")
	writeZip(t, built, map[string]string{"BundleConfig.pb": "config", "base/dex/classes.dex": "code"})
	for _, step := range []struct {
		env     []string
		in, out string
	}{{uploadKey(t, "builder", "Builder"), built, first}, {upload, first, second}} {
		if out, err := runSigning(t, []string{"sh", script, step.in, step.out}, step.env); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	signers, err := runSigning(t, []string{"keytool", "-printcert", "-jarfile", second}, nil)
	if err != nil || strings.Contains(signers, "CN=Builder") || strings.Count(signers, "Owner: CN=Upload") != 1 {
		t.Errorf("want one signature, the upload key's; got %v and\n%s", err, signers)
	}
	bad := filepath.Join(dir, "bad.aab")
	wrong := append(slices.Clone(upload), "ANDROID_UPLOAD_KEYSTORE_PASSWORD=another")
	for name, env := range map[string][]string{"the debug key": uploadKey(t, "upload", "Android Debug"), "a wrong password": wrong} {
		if out, err := runSigning(t, []string{"sh", script, built, bad}, env); err == nil || !strings.Contains(out, "::error::") {
			t.Errorf("%s must be refused; got %v and %s", name, err, out)
		}
	}
	if _, err := os.Stat(bad); !os.IsNotExist(err) {
		t.Errorf("a refused build must leave no file: %v", err)
	}
}

// apksigner comes with the Android SDK, so a stand-in answers with a certificate.
func TestSignAndroidRefusesAnAPKWithAnotherKey(t *testing.T) {
	javaTools(t)
	env := uploadKey(t, "upload", "Upload")
	for signer, signs := range map[string]bool{
		`sha256sum "$(dirname "$(cat "$0.key")")/upload.cer" | cut -d ' ' -f 1`: true,
		"echo 0000": false,
	} {
		sdk, out := t.TempDir(), filepath.Join(t.TempDir(), "signed.apk")
		tools := filepath.Join(sdk, "build-tools/37.0.0")
		if err := os.MkdirAll(tools, 0o750); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(tools, "apksigner"), `#!/bin/sh
if [ "$1" = sign ]; then
	echo "$3" > "$0.key"
	while [ "$1" != --out ]; do shift; done
	cp "$3" "$2"
else
	echo "V2 Signer: certificate SHA-256 digest: $(`+signer+`)"
fi
`, 0o700)
		in := filepath.Join(sdk, "in.apk")
		write(t, in, "apk", 0o600)
		text, err := runSigning(t, []string{"sh", "../../scripts/sign-android.sh", in, out}, append(slices.Clone(env), "ANDROID_HOME="+sdk))
		_, stat := os.Stat(out)
		if (err == nil) != signs || (stat == nil) != signs {
			t.Errorf("signer %q: want signed %v; got %v, file %v and %s", signer, signs, err, stat, text)
		}
	}
}

func entitlements(id, push, domains string) string {
	return fmt.Sprintf(`<plist version="1.0"><dict><key>aps-environment</key><string>%s</string>`+
		`<key>com.apple.developer.associated-domains</key><array><string>%s</string></array>`+
		`<key>application-identifier</key><string>%s</string><key>get-task-allow</key><false/></dict></plist>`, push, domains, id)
}

// The Mac's tools are stand-ins: what counts is what the script asks of them and that it stops at a wrong result.
func TestSignIOSKeepsTheEntitlements(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the stand-ins would hide the Mac's own tools")
	}
	const app, share = "Cadenza.app/", "Cadenza.app/PlugIns/CadenzaShare.appex/"
	const id, shareID = "TEAM1.solutions.mutex.cadenza", "TEAM1.solutions.mutex.cadenza.share-extension"
	good := entitlements(id, "production", "applinks:example.com")
	fakes := map[string]string{
		"security": `echo "security $*" >> "$CALLS"; [ "$1" != cms ] || cat "$4"`,
		"codesign": `[ "$1" = --verify ] && exit; for path; do :; done; cat "$path/entitlements"`,
		"xcodebuild": `while [ $# -gt 0 ]; do case "$1" in -exportOptionsPlist) cat "$2" >> "$CALLS" ;; -exportPath) out=$2 ;; esac; shift; done
ls "$HOME/Library/Developer/Xcode/UserData/Provisioning Profiles" >> "$CALLS"; mkdir -p "$out"; cp "$IPA" "$out/Cadenza.ipa"`,
	}
	const group = `<key>com.apple.security.application-groups</key><array><string>group.solutions.mutex.cadenza</string></array>`
	const shareAsked = `<plist version="1.0"><dict>` + group + `</dict></plist>`
	const signedShare = `<plist version="1.0"><dict>` + group + `<key>application-identifier</key><string>` + shareID +
		`</string><key>get-task-allow</key><false/></dict></plist>`
	run := func(asked, got, exportedShare string) (string, string, error) {
		bin, archive, home := t.TempDir(), t.TempDir(), t.TempDir()
		for name, body := range fakes {
			write(t, filepath.Join(bin, name), "#!/bin/sh\n"+body+"\n", 0o700)
		}
		apps := filepath.Join(archive, "Products/Applications")
		if err := os.MkdirAll(filepath.Join(apps, share), 0o750); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(apps, app, "entitlements"), asked, 0o600)
		write(t, filepath.Join(apps, share, "entitlements"), shareAsked, 0o600)
		ipa, log := filepath.Join(bin, "ipa"), filepath.Join(bin, "calls")
		writeZip(t, ipa, map[string]string{"Payload/" + app + "entitlements": got, "Payload/" + share + "entitlements": exportedShare})
		profile := func(uuid string) string {
			return base64.StdEncoding.EncodeToString([]byte(`<plist version="1.0"><dict><key>UUID</key><string>` + uuid + `</string></dict></plist>`))
		}
		out, err := runSigning(t, []string{"bash", "../../scripts/sign-ios.sh", archive, filepath.Join(bin, "out")}, []string{
			"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + home, "CALLS=" + log, "IPA=" + ipa,
			"APPLE_TEAM_ID=TEAM1", "IOS_DIST_P12_BASE64=cDEy", "IOS_DIST_P12_PASSWORD=made-up", "IOS_PROFILE_NAME=App & Store",
			"IOS_PROFILE_BASE64=" + profile("uuid-app"), "IOS_SHARE_PROFILE_NAME=Share", "IOS_SHARE_PROFILE_BASE64=" + profile("uuid-share")})
		calls, readErr := os.ReadFile(log)
		if readErr != nil {
			t.Fatalf("%v: %s", readErr, out)
		}
		left, readErr := filepath.Glob(filepath.Join(home, "Library/Developer/Xcode/UserData/Provisioning Profiles/*"))
		if readErr != nil || len(left) != 0 || !strings.Contains(string(calls), "security delete-keychain ") {
			t.Errorf("the certificate and the profiles must be gone afterwards; left %v, %v", left, readErr)
		}
		return string(calls), out, err
	}
	// The archive names neither the app's id nor whether it can be debugged: signing adds both.
	asked := strings.NewReplacer("<key>application-identifier</key><string>"+id+"</string>", "", "<key>get-task-allow</key><false/>", "").Replace(good)
	if _, out, err := run(asked, good, strings.ReplaceAll(signedShare, group, "")); err == nil || !strings.Contains(out, "com.apple.security.application-groups") {
		t.Errorf("a share extension without its App Group must be refused; got %v and %s", err, out)
	}
	calls, out, err := run(asked, good, signedShare)
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	requireAll(t, "export", calls, "<string>app-store</string>", "<string>TEAM1</string>", "uuid-app.mobileprovision", "uuid-share.mobileprovision",
		"<key>solutions.mutex.cadenza</key>\n\t\t<string>App &amp; Store</string>", "<key>solutions.mutex.cadenza.share-extension</key>\n\t\t<string>Share</string>")
	for name, c := range map[string][2]string{
		"test notifications":   {asked, entitlements(id, "development", "applinks:example.com")},
		"no links":             {asked, strings.ReplaceAll(good, "associated-domains", "other")},
		"another app":          {asked, entitlements("TEAM1.other", "production", "applinks:example.com")},
		"an app to debug":      {asked, strings.ReplaceAll(good, "<false/>", "<true/>")},
		"a build with no list": {`<plist version="1.0"><dict/></plist>`, good},
	} {
		if _, out, err := run(c[0], c[1], signedShare); err == nil || !strings.Contains(out, "without the right entitlements") {
			t.Errorf("%s must be refused; got %v and %s", name, err, out)
		}
	}
}

// The iPhone app is not only built before a release: it is started and used, on this commit's code, and what it showed is
// kept however the run ends.
func TestTheIPhoneAppIsUsedInTheSimulator(t *testing.T) {
	requireAll(t, "macos.yml ios", workflowJobs(t, "macos.yml")["ios"], "uses: ./.github/workflows/ios.yml")
	job := workflowJobs(t, "ios.yml")["simulator"]
	requireAll(t, "ios.yml simulator", job, `CADENZA_UPDATES: "off"`, "scripts/ios-e2e.sh prepare ", "scripts/ios-e2e.sh run ",
		"if: ${{ always() }}\n        uses: actions/upload-artifact@", "path: ${{ runner.temp }}/ios/keep\n")
	requireNone(t, "ios.yml simulator", job, "secrets.", "continue-on-error")
}
