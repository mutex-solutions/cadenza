//go:build unix

package keys

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// installedVar names the program of a helper that root installed and that the
// user of this test may ask. The test pairs it and leaves it paired.
const installedVar = "CADENZA_E2E_KEYS_INSTALLED"

func TestAnInstalledHelperIsPaired(t *testing.T) {
	program := os.Getenv(installedVar)
	if program == "" {
		t.Skip("no helper is installed for this test: packaging/keyhelper/macos/try.sh does that")
	}
	places, _ := keyhelper.PlacesOn(runtime.GOOS)
	w := onSQLite(t)
	w.helper = program
	d := w.device("browser", w.owner)
	c := w.installed("studio", places)
	c.pair()
	d.compare(c)
	all := d.do("computers", nil).Computers
	if len(all) != 1 || all[0].State != "approved" || slices.Contains(all[0].Buttons, "compare") {
		t.Errorf("the owner sees %+v", all)
	}
	if code, said := c.run("key", "status"); code != 0 || !strings.Contains(said, "paired") || strings.Contains(said, "not paired") {
		t.Errorf("the status: exit %d, %s", code, said)
	}
}

// installed is a computer whose helper the service manager runs. The command
// finds it through links in the folder that stands for a computer otherwise.
func (w *world) installed(name string, places keyhelper.Places) *computer {
	w.Helper()
	c := &computer{world: w, name: name, dir: w.at(name)}
	for _, d := range []string{c.dir, c.in("home"), c.in("work")} {
		if err := os.Mkdir(d, 0o700); err != nil {
			w.Fatal(err)
		}
	}
	w.write(filepath.Join(name, "authority.pem"), string(w.ca.pem))
	for link, to := range map[string]string{"state": places.State, "control.sock": places.Socket} {
		if err := os.Symlink(to, c.in(link)); err != nil {
			w.Fatal(err)
		}
	}
	c.login()
	return c
}
