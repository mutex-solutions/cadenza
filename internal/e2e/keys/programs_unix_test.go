//go:build unix

package keys

import (
	"bytes"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// What everyday programs do with a key: "works" reads the private package,
// "not used" never shows its pass to the helper, "fails" shows it and still gets
// nothing. go test -v prints the table. None of them leaves the computer.
func TestEverydayPrograms(t *testing.T) {
	w := onSQLite(t)
	d := w.device("browser", w.owner)
	c := w.allowed("studio", d)
	const about = registryURL + "/" + packageName
	const reads = `require("https"); fetch("` + about + `", {headers: {authorization: "Bearer " + process.env.NPM_TOKEN}}).then((r) => r.text()).then(console.log, (e) => { console.error(String(e.cause ?? e)); process.exit(1); })`
	for _, p := range []struct {
		name, needs, script, want string
		file                      map[string]string
	}{
		{"npm", "npm", "npm view " + packageName + " dist-tags.latest", "works", nil},
		{"npm where the project names a proxy", "npm", "npm view " + packageName + " dist-tags.latest", "works",
			map[string]string{".npmrc": "https-proxy=http://127.0.0.1:1\nproxy=http://127.0.0.1:1\nnoproxy=" + registryName + "\n"}},
		{"npm through sh", "npm", `sh -c 'npm view ` + packageName + ` dist-tags.latest'`, "works", nil},
		{"npm through a script of the project", "npm", "npm run --silent look", "works",
			map[string]string{"package.json": `{"scripts":{"look":"npm view ` + packageName + ` dist-tags.latest"}}`}},
		{"curl with the pass", "curl", `printf 'Authorization: Bearer %s\n' "$NPM_TOKEN" | curl -sS -H @- ` + about, "works", nil},
		{"curl alone", "curl", "curl -sS -w '%{http_code}' " + about, "not used", nil},
		{"git with the pass", "git", `git -c http.extraHeader="Authorization: Bearer $NPM_TOKEN" ls-remote ` + about + `.git`, "not used", nil}, // it trusts certificates of its own
		{"git told of the certificates", "git", `GIT_SSL_CAINFO="$SSL_CERT_FILE" git -c http.extraHeader="Authorization: Bearer $NPM_TOKEN" ls-remote ` + about + `.git`, "works", nil},
		{"git alone", "git", "git ls-remote " + about + ".git", "not used", nil},
		{"Python", "python3", `python3 -c 'import os, urllib.request as u; print(u.urlopen(u.Request("` + about + `", headers={"Authorization": "Bearer " + os.environ["NPM_TOKEN"]})).read().decode())'`, "works", nil},
		{"Node told to use the proxy", "node", `NODE_USE_ENV_PROXY=1 node -e '` + reads + `'`, "works", nil},
		// It goes past the proxy. The name leads nowhere here, so that it stays on this computer.
		{"Node alone", "node", `node -e 'require("dns").lookup = (name, options, done) => done(new Error("not through the proxy")); ` + reads + `'`, "not used", nil},
		{"gh, which has another host", "gh", "GH_TOKEN=made-up gh api user", "not used", nil},
		{"Go", "sh", "", "works", nil},
	} {
		if !installed(p.needs, "--version") && p.needs != "sh" {
			t.Logf("%-40s not on this computer", p.name)
			continue
		}
		for _, name := range []string{".npmrc", "package.json"} {
			_ = os.Remove(c.in("work/" + name))
			if text := p.file[name]; text != "" {
				c.write("studio/work/"+name, text)
			}
		}
		got := "fails"
		if p.script == "" { // the test's own program is a Go program
			u := c.work(d)
			if g := u.get(); g.Status == http.StatusOK {
				got = "works"
			}
			u.exit()
			u.over(t)
		} else {
			u := c.use("sh", "-c", p.script)
			d.send(u.id)
			code := u.over(t)
			switch said := u.printed(); {
			case strings.HasSuffix(strings.TrimSpace(u.text()), "key not used"):
				got = "not used"
			case code == 0 && (strings.Contains(said, "1.0.0") || strings.Contains(said, "refs/heads/main")):
				got = "works"
			}
			if got != p.want {
				t.Logf("%s printed %.400s and said %.600s", p.name, u.printed(), u.text())
			}
		}
		t.Logf("%-40s %s", p.name, got)
		if got != p.want {
			t.Errorf("%s: %s, want %s", p.name, got, p.want)
		}
	}
	w.nothingOpen()
}

// Every call about keys is made here by a real part: the command, the helper
// or the browser. Between them stands what the person presses.
func TestEveryCallIsMadeByARealPart(t *testing.T) {
	onDatabases(t, func(t *testing.T, w *world) {
		d := w.device("browser", w.owner)
		c := w.allowed("studio", d)
		u := c.work(d)
		d.do("stop", does{"id": u.id})
		w.closed(u.id, "stop")
		u.exit()
		u.over(t)
		// Block ends what waits. The computer may ask again only after Allow again.
		u = c.asks()
		d.presses("block", c, "blocked")
		u.ends(3, "no key: stopped")
		c.isBlocked()
		d.do("computers", nil)
		d.presses("allowAgain", c, "approved")
		w.exec(`UPDATE key_helpers SET unanswered = 0, retry_at = 0`)
		u = c.asks()
		s := d.do("history", nil)
		if len(s.Rows) != 3 || s.Rows[0].ID != u.id || s.Rows[0].Title != registryName || s.Rows[0].Outcome != "Waiting for you" {
			t.Errorf("the history: %s", s.all())
		}
		d.do("card", does{"id": u.id})
		d.do("refuse", nil)
		u.ends(3, "no key: refused")
		if s := d.do("press", does{"button": "remove", "machine": c.machine}); s.Error != "" || len(s.Computers) != 0 {
			t.Errorf("removing: %s", s.all())
		}
		// The same helper comes back as one that waits for the person, whose pin still fits.
		c.pair()
		s = d.do("computers", nil)
		if len(s.Computers) != 1 || s.Computers[0].State != "pending" || !slices.Equal(s.Computers[0].Buttons, []string{"allow", "remove"}) {
			t.Fatalf("paired again: %s", s.all())
		}
		d.presses("allow", c, "approved")
		c.again(d)
		for _, e := range spec.KeyEndpoints {
			if w.front.calls(e.Name) == 0 {
				t.Errorf("nobody made the call %s", e.Name)
			}
		}
	})
}

// presses is one button at a computer, and what it is after it.
func (d *device) presses(button string, c *computer, state string) {
	d.w.Helper()
	s := d.do("press", does{"button": button, "machine": c.machine})
	if s.Error != "" || s.Failed != "" || len(s.Computers) != 1 || s.Computers[0].State != state {
		d.w.Fatalf("%s: %s", button, s.all())
	}
}

func (c *computer) isBlocked() {
	c.Helper()
	if code, said := c.run("key", "use", "npm", "--", "true"); code == 0 || !strings.Contains(said, "blocked") {
		c.Errorf("a blocked computer asks: exit %d, %s", code, said)
	}
	if code, said := c.run("key", "pair"); code != 0 || !strings.Contains(said, "blocked") {
		c.Errorf("a blocked computer pairs: exit %d, %s", code, said)
	}
}

// The command people get has nothing of the trial: no folder in its
// environment leads it to another helper.
func TestTheCommandForPeopleHasNoTrialPath(t *testing.T) {
	w := onSQLite(t)
	path := w.at("cadenza-for-people")
	if said, err := exec.CommandContext(t.Context(), "go", "build", "-tags", "nodynamic", "-o", path, "../../../cmd/cadenza").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, said)
	}
	b, err := os.ReadFile(path)
	if err != nil || bytes.Contains(b, []byte("CADENZA_KEYHELPER_TRIAL")) {
		t.Errorf("it knows the folder of a trial; %v", err)
	}
	if runtime.GOOS == "darwin" {
		t.Skip("on a Mac only the trial's command trusts the made-up server")
	}
	if _, err := os.Stat("/run/cadenza-keyhelper"); err == nil {
		t.Skip("a helper is installed here")
	}
	d := w.device("browser", w.owner)
	c := w.allowed("studio", d)
	cmd := c.command("key", "status")
	cmd.Path, cmd.Env = path, append(cmd.Env, "SSL_CERT_FILE="+c.in("authority.pem"))
	p := w.start(cmd, "for-people")
	if code := p.over(t); code == 0 || !strings.Contains(p.text(), "key helper doesn't answer on this computer") {
		t.Errorf("exit %d, %s", code, p.text())
	}
	// Off here, the command isn't there either.
	cmd = c.command("key", "status")
	cmd.Env = slices.DeleteFunc(cmd.Env, func(line string) bool { return strings.HasPrefix(line, "CADENZA_AGENT_KEYS=") })
	p = w.start(cmd, "off")
	if code := p.over(t); code == 0 || strings.Contains(p.text(), "paired") {
		t.Errorf("switched off: exit %d, %s", code, p.text())
	}
}
