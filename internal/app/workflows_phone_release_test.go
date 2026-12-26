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
	esac
	[ "$last" != --jq ] || filter=$arg
	last=$arg
done
[ -z "$file" ] || jq -r "$filter" "$DIR/$file"
`

const twoReviewers = `{"protection_rules": [{"type": "branch_policy"}, {"type": "required_reviewers", "reviewers": [{"type": "User"}, {"type": "User"}]}]}`

// outside is what a run of phone-release.yml finds.
type outside struct {
	tag      string            // the release it is about
	store    string            // the version in the App Store
	releases []string          // "tag:runtime" of each one that is out
	files    map[string]string // what GitHub answers, by the names in phoneReleaseGH
}

// phoneRelease runs a step of the job "way" or "send".
func phoneRelease(t *testing.T, job, step string, is outside, env ...string) (calls, output string, err error) {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("needs jq")
	}
	dir := t.TempDir()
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
		append(env, "DIR="+dir, "TAG="+is.tag, "GITHUB_OUTPUT="+out, "GITHUB_STEP_SUMMARY="+out, "GITHUB_SERVER_URL=https://github.com")...)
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
		{"the old line while the stores review a new minor", "v0.3.8", "0.3.7", append(line, "v0.4.0:0.4.0"), "way=ota runtime=0.3.7 store=0.3.7"},
		{"the store build itself", "v0.3.7", "0.3.7", line[:2], "way=none runtime=0.3.7 store=0.3.7"},
		{"the App Store is past the line", "v0.3.8", "0.4.0", append(line, "v0.4.0:0.4.0"), "way=none runtime=0.3.7 store=0.4.0"},
		{"not published", "v0.9.0", "0.3.7", line, ""},
		{"a candidate", "v0.9.0-rc.1", "0.3.7", line, ""},
		{"a version nobody released", "v0.3.8", "1.0.0", line, ""},
		{"an answer that is no version", "v0.3.8", "0.3.7 way=ota", line, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, got, err := phoneRelease(t, "way", "Compare with the App Store", outside{tag: c.tag, store: c.store, releases: c.releases})
			if strings.TrimSpace(strings.ReplaceAll(got, "\n", " ")) != c.want || (err == nil) != (c.want != "") {
				t.Errorf("got %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

// The environment is not made by this repository. Without reviewers its job would start by itself.
func TestNothingGoesOverTheAirUnasked(t *testing.T) {
	releases := []string{"v0.3.7:0.3.7", "v0.3.8:0.3.7"}
	for _, step := range [][2]string{{"way", "Compare with the App Store"}, {"send", "It is still the one to send"}} {
		for body, ok := range map[string]bool{
			twoReviewers: true,
			`{"protection_rules": [{"type": "branch_policy"}]}`: false,
			`{"protection_rules": []}`:                          false,
			`{}`:                                                false,
			"":                                                  false,
			"not found":                                         false,
		} {
			_, _, err := phoneRelease(t, step[0], step[1], outside{"v0.3.8", "0.3.7", releases, map[string]string{"environment": body}})
			if (err == nil) != ok {
				t.Errorf("%s with %q: %v, want it to pass: %v", step[1], body, err, ok)
			}
		}
	}

	requireNone(t, "phone-release.yml", readWorkflow(t, "phone-release.yml"), "secrets.")
	jobs := workflowJobs(t, "phone-release.yml")
	requireAll(t, "phone-release.yml way", jobs["way"],
		"github.ref == 'refs/heads/main' && (github.event_name == 'workflow_dispatch' ||",
		"github.event.workflow_run.conclusion == 'success' &&",
		"github.event.workflow_run.event == 'push' &&",
		"github.event.workflow_run.head_repository.full_name == github.repository &&",
		"!contains(github.event.workflow_run.head_branch, '-')",
		"\n      actions: write", "\n    outputs:\n      way: ${{ steps.way.outputs.way }}\n", "\n        id: way\n")
	// The steps are compared with what is around them, so that nothing skips the second look.
	requireAll(t, "phone-release.yml send", jobs["send"],
		"\n    needs: way\n    if: needs.way.outputs.way == 'ota'\n    environment: phone-release\n", "\n      actions: write",
		"\n      - name: It is still the one to send\n        run: |\n", "\n      - name: Start ota.yml\n        run: |\n")
	if strings.Index(jobs["send"], "It is still the one to send") > strings.Index(jobs["send"], "Start ota.yml") {
		t.Error("phone-release.yml must look again before it starts ota.yml")
	}

	if _, _, err := phoneRelease(t, "send", "It is still the one to send", outside{"v0.3.8", "0.3.7", releases, nil}); err != nil {
		t.Errorf("an approved release is refused: %v", err)
	}
	if _, _, err := phoneRelease(t, "send", "It is still the one to send", outside{"v0.3.8", "0.3.7", append(releases, "v0.3.9:0.3.7"), nil}); err == nil {
		t.Error("an approval that comes after a newer release would take phones back")
	}
	calls, _, err := phoneRelease(t, "send", "Start ota.yml", outside{"v0.3.8", "0.3.7", releases, nil})
	if want := "gh workflow run ota.yml --ref main --repo o/r -f ref=v0.3.8 -f platform=all -f message=v0.3.8\n"; calls != want || err != nil {
		t.Errorf("got %q, %v; want %q", calls, err, want)
	}
}

func TestANewerReleaseTakesThePlaceOfAWaitingOne(t *testing.T) {
	calls, _, err := phoneRelease(t, "way", "Older releases stop waiting",
		outside{files: map[string]string{"waiting": `{"workflow_runs": [{"id": 11}, {"id": 12}, {"id": 13}]}`}}, "GITHUB_RUN_ID=13")
	if err != nil {
		t.Fatal(err)
	}
	requireAll(t, "calls", calls, "gh run cancel 11 --repo o/r\n", "gh run cancel 12 --repo o/r\n")
	requireNone(t, "calls", calls, "gh run cancel 13")
}

func TestTheApprovalPageSaysWhatHappens(t *testing.T) {
	for way, want := range map[string]string{
		"ota":   "### v0.3.8 can go over the air\n\nThe App Store has 0.3.7,",
		"store": "### v0.3.8 needs a store build\n",
		"none":  "### v0.3.8 goes to no phone\n",
	} {
		_, page, err := phoneRelease(t, "way", "Say what there is to approve", outside{tag: "v0.3.8"},
			"WAY="+way, "RUNTIME=0.3.7", "STORE=0.3.7")
		if err != nil || !strings.HasPrefix(page, want) || strings.Count(page, "### ") != 1 {
			t.Errorf("%s: %v\n%s", way, err, page)
		}
	}
}
