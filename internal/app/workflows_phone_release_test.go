// These tests run the last step of a phone release (phone-release.yml) with stand-ins for GitHub and the App Store.
package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// phoneReleaseGH answers from the files in $DIR, through the caller's own --jq filter.
const phoneReleaseGH = `echo "gh $*" >>"$CALLS"
filter=.
for arg; do
	case $arg in
		*/releases\?*) file=releases ;;
		*app.json\?ref=refs/tags/*) file=${arg##*/} ;;
		*/environments/phone-release) file=environment ;;
		*/runs\?status=waiting*) file=waiting ;;
		*/ios-testflight.yml/runs\?event=workflow_run\&status=success*) file=uploads ;;
		*/actions/runs/*/jobs\?*) file=${arg%/jobs*} file=jobs-${file##*/} ;;
	esac
	[ "$last" != --jq ] || filter=$arg
	last=$arg
done
[ ! -f "$DIR/$file" ] || jq -r "$filter" "$DIR/$file"
`

const twoReviewers = `{"protection_rules": [{"type": "branch_policy"}, {"type": "required_reviewers", "reviewers": [{"type": "User"}, {"type": "User"}]}]}`

// outside is what a run of phone-release.yml finds.
type outside struct {
	tag      string            // the release it is about
	store    string            // the version in the App Store
	releases []string          // "tag:runtime" of each one that is out
	files    map[string]string // what GitHub answers, by the names in phoneReleaseGH
}

// phoneRelease runs a step of phone-release.yml.
func phoneRelease(t *testing.T, job, step string, is outside, env ...string) (calls, output string, err error) {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("needs jq")
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "whats-new"), 0o700); err != nil {
		t.Fatal(err)
	}
	list := []string{`{"tag_name": "v0.9.0", "draft": true}`, `{"tag_name": "v0.9.0-rc.1", "prerelease": true}`}
	for _, release := range is.releases {
		name, runtime, _ := strings.Cut(release, ":")
		list = append(list, `{"tag_name": "`+name+`", "draft": false, "prerelease": false}`)
		write(t, filepath.Join(dir, name), fmt.Sprintf(`{"expo": {"version": %q, "runtimeVersion": %q, "ios": {"bundleIdentifier": "a.b"}}}`,
			strings.TrimPrefix(name, "v"), runtime), 0o600)
	}
	write(t, filepath.Join(dir, "releases"), "["+strings.Join(list, ",")+"]", 0o600)
	write(t, filepath.Join(dir, "environment"), twoReviewers, 0o600)
	for name, body := range is.files {
		write(t, filepath.Join(dir, name), body, 0o600)
	}
	answer := `{"resultCount": 0, "results": []}`
	if is.store != "" {
		answer = `{"resultCount": 1, "results": [{"version": "` + is.store + `"}]}`
	}
	out := filepath.Join(dir, "output")
	calls, err = runStep(t, "phone-release.yml", job, step,
		map[string]string{"gh": phoneReleaseGH, "curl": "echo '" + answer + "'\n"},
		append(env, "DIR="+dir, "TAG="+is.tag, "WHATS_NEW="+filepath.Join(dir, "whats-new"),
			"GITHUB_OUTPUT="+out, "GITHUB_ENV="+out, "GITHUB_STEP_SUMMARY="+out, "GITHUB_SERVER_URL=https://github.com")...)
	body, readErr := os.ReadFile(out)
	if readErr != nil && !os.IsNotExist(readErr) {
		t.Fatal(readErr)
	}
	return calls, string(body), err
}

func TestHowAReleaseReachesPhones(t *testing.T) {
	line := []string{"v0.3.3:0.3.3", "v0.3.7:0.3.7", "v0.3.8:0.3.7"}
	for _, c := range []struct {
		name, tag, store string
		releases         []string
		want             string // "" when the step must fail
	}{
		{"the App Store has its native side", "v0.3.8", "0.3.7", line, "way=ota runtime=0.3.7 store=0.3.7"},
		{"its native side is still in review", "v0.3.8", "0.3.3", line, "way=store runtime=0.3.7 store=0.3.3"},
		{"no app yet", "v0.3.8", "", line, "way=store runtime=0.3.7 store="},
		{"a newer one has the same native side", "v0.3.7", "0.3.7", line, "way=none runtime=0.3.7 store=0.3.7"},
		{"a newer one is a store build", "v0.3.9", "0.3.7", append(line, "v0.3.9:0.3.7", "v0.3.10:0.3.10"), "way=ota runtime=0.3.7 store=0.3.7"},
		{"the store build before it was never submitted", "v0.3.11", "0.3.7", append(line, "v0.3.10:0.3.10", "v0.3.11:0.3.10"), "way=store runtime=0.3.10 store=0.3.7"},
		{"a new minor", "v0.4.0", "0.3.7", append(line, "v0.4.0:0.4.0"), "way=store runtime=0.4.0 store=0.3.7"},
		{"a new minor with the same native side", "v0.4.0", "0.3.7", append(line, "v0.4.0:0.3.7"), "way=ota runtime=0.3.7 store=0.3.7"},
		{"a new minor has the old line's native side", "v0.3.8", "0.3.7", append(line, "v0.4.0:0.3.7"), "way=none runtime=0.3.7 store=0.3.7"},
		{"a newer store build", "v0.4.0", "0.3.7", append(line, "v0.4.0:0.4.0", "v0.4.1:0.4.1"), "way=none runtime=0.4.0 store=0.3.7"},
		{"the old line while the stores review a new minor", "v0.3.8", "0.3.7", append(line, "v0.4.0:0.4.0"), "way=ota runtime=0.3.7 store=0.3.7"},
		{"the store build itself", "v0.3.7", "0.3.7", line[:2], "way=none runtime=0.3.7 store=0.3.7"},
		{"the App Store is past the line", "v0.3.8", "0.4.0", append(line, "v0.4.0:0.4.0"), "way=none runtime=0.3.7 store=0.4.0"},
		{"not published", "v0.9.0", "0.3.7", line, ""},
		{"a candidate", "v0.9.0-rc.1", "0.3.7", line, ""},
		{"a version nobody released", "v0.3.8", "1.0.0", line, ""},
		{"an answer that is no version", "v0.3.8", "0.3.7 way=ota", line, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, got, err := phoneRelease(t, "way", "Compare with the App Store", outside{c.tag, c.store, c.releases,
				map[string]string{"whats-new/" + strings.TrimPrefix(c.tag, "v") + ".txt": "Faster.\n"}})
			if strings.TrimSpace(strings.ReplaceAll(got, "\n", " ")) != c.want || (err == nil) != (c.want != "") {
				t.Errorf("got %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

// The environment is not made by this repository. Without reviewers its job would start by itself.
func TestNothingGoesOverTheAirUnasked(t *testing.T) {
	releases := []string{"v0.3.7:0.3.7", "v0.3.8:0.3.7", "v0.3.9:0.3.9"}
	for _, step := range [][2]string{{"way", "Compare with the App Store"}, {"send", "It is still the one to send"},
		{"submit", "It is still the one to submit"}} {
		for body, ok := range map[string]bool{
			twoReviewers: true,
			`{"protection_rules": [{"type": "branch_policy"}]}`: false,
			`{"protection_rules": []}`:                          false,
			`{}`:                                                false,
			"":                                                  false,
			"not found":                                         false,
		} {
			for tag, way := range map[string]string{"v0.3.8": "ota", "v0.3.9": "store"} {
				_, _, err := phoneRelease(t, step[0], step[1], outside{tag, "0.3.7", releases,
					map[string]string{"environment": body, "whats-new/0.3.9.txt": "Faster."}}, "WAY="+way)
				if (err == nil) != ok {
					t.Errorf("%s of %s with %q: %v, want it to pass: %v", step[1], tag, body, err, ok)
				}
			}
		}
	}

	jobs := workflowJobs(t, "phone-release.yml")
	requireNone(t, "phone-release.yml way", jobs["way"], "secrets.", "\n    environment:")
	requireNone(t, "phone-release.yml send", jobs["send"], "secrets.")
	requireAll(t, "phone-release.yml way", jobs["way"],
		"github.ref == 'refs/heads/main' && (github.event_name == 'workflow_dispatch' ||",
		"github.event.workflow_run.conclusion == 'success' &&",
		"github.event.workflow_run.event == 'push' &&",
		"github.event.workflow_run.head_repository.full_name == github.repository &&",
		"!contains(github.event.workflow_run.head_branch, '-')",
		"\n      actions: write", "\n    outputs:\n      way: ${{ steps.way.outputs.way }}\n", "\n        id: way\n")
	// The steps are compared with what is around them, so that nothing skips the second look.
	requireAll(t, "phone-release.yml send", jobs["send"],
		"\n    needs: way\n    if: needs.way.outputs.way == 'ota' || needs.way.outputs.way == 'store'\n    environment: phone-release\n",
		"\n      actions: write", "\n      - name: It is still the one to send\n        env:\n          WAY: ${{ needs.way.outputs.way }}\n        run: |\n",
		"\n      - name: Start ota.yml\n        if: needs.way.outputs.way == 'ota'\n        run: |\n")
	requireAll(t, "phone-release.yml submit", jobs["submit"],
		"\n    needs: [way, send]\n    if: needs.way.outputs.way == 'store'\n    environment: distribution\n",
		"\n      - name: It is still the one to submit\n        env:\n          GH_TOKEN: ${{ github.token }}\n          WAY: ${{ needs.way.outputs.way }}\n        run: |\n")
	if strings.Index(jobs["submit"], "It is still the one to submit") > strings.Index(jobs["submit"], "fastlane ios submit") {
		t.Error("phone-release.yml must look again before it submits")
	}
	if strings.Index(jobs["send"], "It is still the one to send") > strings.Index(jobs["send"], "Start ota.yml") {
		t.Error("phone-release.yml must look again before it starts ota.yml")
	}

	if _, _, err := phoneRelease(t, "send", "It is still the one to send", outside{"v0.3.8", "0.3.7", releases, nil}, "WAY=ota"); err != nil {
		t.Errorf("an approved release is refused: %v", err)
	}
	if _, _, err := phoneRelease(t, "send", "It is still the one to send", outside{"v0.3.8", "0.3.7", append(releases, "v0.3.10:0.3.7"), nil}, "WAY=ota"); err == nil {
		t.Error("an approval that comes after a newer release would take phones back")
	}
	if _, _, err := phoneRelease(t, "send", "It is still the one to send", outside{"v0.3.8", "0.3.7", releases, nil}, "WAY=store"); err == nil {
		t.Error("an approval of a store build sends an update")
	}
	calls, _, err := phoneRelease(t, "send", "Start ota.yml", outside{"v0.3.8", "0.3.7", releases, nil})
	if want := "gh workflow run ota.yml --ref main --repo o/r -f ref=v0.3.8 -f platform=all -f message=v0.3.8\n"; calls != want || err != nil {
		t.Errorf("got %q, %v; want %q", calls, err, want)
	}
}

func TestANewerReleaseTakesThePlaceOfAWaitingOne(t *testing.T) {
	waiting := map[string]string{"waiting": `{"workflow_runs": [
		{"id": 11, "display_title": "Phone release v0.3.8"}, {"id": 12, "display_title": "Phone release v0.3.9"},
		{"id": 13, "display_title": "Phone release v0.3.10"}, {"id": 14, "display_title": "Phone release v0.3.10"},
		{"id": 15, "display_title": "Phone release v0.4.0"}]}`, "whats-new/0.4.0.txt": "New."}
	// 0.3.8 goes over the air to the phones people have, 0.3.9 and 0.3.10 are store builds with one native side.
	calls, _, err := phoneRelease(t, "way", "Older releases stop waiting", outside{"v0.3.10", "0.3.7",
		[]string{"v0.3.7:0.3.7", "v0.3.8:0.3.7", "v0.3.9:0.3.9", "v0.3.10:0.3.9", "v0.4.0:0.4.0"}, waiting}, "GITHUB_RUN_ID=14")
	if err != nil {
		t.Fatal(err)
	}
	requireAll(t, "calls", calls, "gh run cancel 12 --repo o/r\n", "gh run cancel 13 --repo o/r\n")
	requireNone(t, "calls", calls, "gh run cancel 11", "gh run cancel 14", "gh run cancel 15")
}

// Without its What's New a store build is not even asked for.
func TestAStoreBuildNeedsItsWhatsNew(t *testing.T) {
	for text, want := range map[string]string{
		"Faster.\n": "way=store", " \n\n": "way=text", "": "way=text",
		strings.Repeat("é", 4000): "way=store", strings.Repeat("é", 4001): "way=text",
	} {
		_, got, err := phoneRelease(t, "way", "Compare with the App Store", outside{"v0.3.8", "0.3.3",
			[]string{"v0.3.3:0.3.3", "v0.3.8:0.3.7"}, map[string]string{"whats-new/0.3.8.txt": text}})
		if err != nil || !strings.HasPrefix(got, want+"\n") {
			t.Errorf("%d characters: %q, %v; want %s", len([]rune(text)), got, err, want)
		}
	}
}

// Candidates and runs by hand make builds of the same version.
func TestTheBuildOfTheTagIsSubmitted(t *testing.T) {
	const step = "Find the build of this tag"
	uploads := `{"workflow_runs": [{"run_number": 52, "display_title": "iOS to TestFlight v0.4.0-rc.2"},
		{"run_number": 50, "id": 7, "display_title": "iOS to TestFlight v0.4.0"}, {"run_number": 9, "display_title": "iOS to TestFlight v0.4.0"},
		{"run_number": 53, "display_title": "iOS to TestFlight v0.4.01"}]}`
	job := `{"jobs": [{"name": "Newest release line", "conclusion": "success"}, {"name": "Upload to TestFlight", "conclusion": "success"}]}`
	_, got, err := phoneRelease(t, "submit", step, outside{tag: "v0.4.0", files: map[string]string{"uploads": uploads, "jobs-7": job}})
	if got != "BUILD=1000050\n" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
	if _, got, err := phoneRelease(t, "submit", step, outside{tag: "v0.5.0", files: map[string]string{"uploads": uploads}}); err == nil {
		t.Errorf("a tag without a build gets %q", got)
	}
	skipped := map[string]string{"uploads": uploads, "jobs-7": strings.Replace(job, `TestFlight", "conclusion": "success"`, `TestFlight", "conclusion": "skipped"`, 1)}
	if _, got, err := phoneRelease(t, "submit", step, outside{tag: "v0.4.0", files: skipped}); err == nil {
		t.Errorf("a run that uploaded nothing gives %q", got)
	}
	testflight := readWorkflow(t, "ios-testflight.yml")
	requireAll(t, "ios-testflight.yml", testflight, "code=$((1000000 + GITHUB_RUN_NUMBER))", "\n    name: Upload to TestFlight\n",
		"\nrun-name: iOS to TestFlight ${{ github.event.workflow_run.head_branch || github.ref_name }}")
}

func TestTheApprovalPageSaysWhatHappens(t *testing.T) {
	for way, want := range map[string]string{
		"ota":   "### v0.3.8 can go over the air\n\nThe App Store has 0.3.7,",
		"store": "### v0.3.8 needs a store build\n",
		"text":  "### v0.3.8 needs a store build, and its What's New is missing\n",
		"none":  "### v0.3.8 goes to no phone\n",
	} {
		_, page, err := phoneRelease(t, "way", "Say what there is to approve", outside{tag: "v0.3.8", files: map[string]string{"whats-new/0.3.8.txt": "- Faster.\n- Smaller."}},
			"WAY="+way, "RUNTIME=0.3.7", "STORE=0.3.7")
		if err != nil || !strings.HasPrefix(page, want) || strings.Count(page, "### ") != 1 {
			t.Errorf("%s: %v\n%s", way, err, page)
		}
		if way == "store" {
			requireAll(t, "the page", page, "\n> - Faster.\n> - Smaller.\n")
		}
	}
}
