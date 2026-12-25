package app

import (
	"maps"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// To change whether the update check begins by itself: change
// account.UpdateCheckDefaultOn, then
//
//	CADENZA_UPDATE_CHECK_TEXTS=write go test ./internal/app -run UpdateCheckTexts
//
// testdata/update-check-texts.txt holds both wordings of every passage outside
// the web app that says which it is. The web app goes by the server's state.
// The passages of CHANGELOG.md leave that file once their release is out.
type updateCheckText struct{ file, on, asks string }

func (x updateCheckText) wording(on bool) (says, other string) {
	if on {
		return x.on, x.asks
	}
	return x.asks, x.on
}

// readUpdateCheckTexts returns the passages, and the files they are in.
func readUpdateCheckTexts(t *testing.T) (texts []updateCheckText, files map[string]string) {
	t.Helper()
	read := func(name string) string {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	files = map[string]string{}
	for i, part := range strings.Split("\n"+read("testdata/update-check-texts.txt"), "\n=== ")[1:] {
		file, rest, _ := strings.Cut(part, "\n--- on\n")
		on, asks, ok := strings.Cut(rest, "\n--- asks\n")
		if !ok {
			t.Fatalf("passage %d has not both wordings: %q", i, part)
		}
		texts = append(texts, updateCheckText{file, on, strings.TrimSuffix(asks, "\n")})
		files[file] = read("../../" + file)
	}
	return texts, files
}

// inWords returns files with every passage as it is for on. Each passage must
// be there once, in one wording or the other.
func inWords(t *testing.T, texts []updateCheckText, files map[string]string, on bool) map[string]string {
	t.Helper()
	out := maps.Clone(files)
	for _, x := range texts {
		says, other := x.wording(on)
		body := out[x.file]
		if strings.Count(body, says)+strings.Count(body, other) != 1 {
			t.Errorf("%s has neither or both of these once:\n%s\n---\n%s", x.file, says, other)
		}
		out[x.file] = strings.Replace(body, other, says, 1)
	}
	return out
}

// One constant decides whether the check begins by itself, and the texts say
// what it decides.
func TestUpdateCheckTextsSayWhatTheDefaultIs(t *testing.T) {
	if (Config{}).accountConfig().UpdateCheckAsks == account.UpdateCheckDefaultOn {
		t.Error("the server does not follow account.UpdateCheckDefaultOn")
	}
	texts, files := readUpdateCheckTexts(t)
	for file, want := range inWords(t, texts, files, account.UpdateCheckDefaultOn) {
		if files[file] == want {
			continue
		}
		if os.Getenv("CADENZA_UPDATE_CHECK_TEXTS") != "write" {
			t.Errorf("on by default is %v, but %s says otherwise; updatecheck_texts_test.go says how to change it", account.UpdateCheckDefaultOn, file)
			continue
		}
		info, err := os.Stat("../../" + file)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("../../"+file, []byte(want), info.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
	}
}

// Both wordings are ready: each file can be turned into the other one and
// back, and nothing left in it says the opposite.
func TestUpdateCheckTextsForBothDefaults(t *testing.T) {
	texts, files := readUpdateCheckTexts(t)
	opposite := map[bool]*regexp.Regexp{
		true:  regexp.MustCompile(`(?i)admin says? yes|admin(\s+of that server)?(\s+has)? said yes|say yes|asking an admin`),
		false: regexp.MustCompile(`(?i)first whole day|within that( first)? day|in (the|its) first day|update check[^.|]{0,30}on by default|with the check on`),
	}
	for _, on := range []bool{true, false} {
		said := inWords(t, texts, files, on)
		for file, body := range said {
			if found := opposite[on].FindAllString(body, -1); found != nil {
				t.Errorf("on by default %v: %s still says %q", on, file, found)
			}
		}
		if back := inWords(t, texts, inWords(t, texts, said, !on), on); !maps.Equal(back, said) {
			t.Errorf("on by default %v: the files don't come back as they were", on)
		}
	}
}

// Admin shows what came of the last try in these words: the docs explain them.
func TestUpdateCheckDocsExplainEveryResult(t *testing.T) {
	_, files := readUpdateCheckTexts(t)
	for _, result := range []string{"`unreachable`", "`bad_answer`", "`http_401`", "`http_409`", "Any other `http_`"} {
		if !strings.Contains(files["docs/update-check.md"], "- "+result) {
			t.Errorf("docs/update-check.md does not explain %s", result)
		}
	}
}
