//go:build unix

package keys

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// device is a browser of the owner, with the web app's own code. What it keeps
// lies in a file, and outlives it.
type device struct {
	w     *world
	name  string
	token string
	*proc
	in  io.WriteCloser
	out *bufio.Reader
}

// seen is what the person sees after they did something.
type seen struct {
	Offered   *bool
	Computers []struct {
		Machine, Name, State, Warn, Why string
		Round                           int
		Fits                            bool
		Buttons                         []string
	}
	Words []string
	Rows  []struct{ ID, State, Title, About, Outcome string }

	Step, Stop, Line, Warning, Next string
	Face                            *struct {
		Name, Address, Until, Warn, Label string
		Says                              []string
	}
	Typed int

	State, Result, Title, Address string
	Lines                         []struct{ Name, Value string }

	Error, Failed, Kind string
}

type does map[string]any

func (w *world) device(name, token string) *device {
	w.Helper()
	d := &device{w: w, name: name, token: token}
	d.open()
	return d
}

// open starts the browser; after a kill, on what it had stored.
func (d *device) open() {
	d.w.Helper()
	cmd := exec.Command(d.w.node, d.w.tools.device, d.w.bundle, d.w.at(d.name+".storage")) //nolint:noctx,gosec // the test's own program; the cleanup ends it
	cmd.Dir = d.w.dir
	cmd.Env = []string{"CADENZA_URL=" + d.w.front.URL, "CADENZA_TOKEN=" + d.token, "NODE_EXTRA_CA_CERTS=" + d.w.at("authority.pem"), "PATH=" + os.Getenv("PATH")}
	in, err := cmd.StdinPipe()
	if err != nil {
		d.w.Fatal(err)
	}
	r, o, err := os.Pipe()
	if err != nil {
		d.w.Fatal(err)
	}
	cmd.Stdout = o
	d.proc, d.in, d.out = d.w.start(cmd, d.name), in, bufio.NewReader(r)
	o.Close()
	d.w.Cleanup(func() { r.Close() })
	if s := d.do("offered", nil); s.Failed != "" {
		d.w.Fatalf("%s: %s", d.name, s.Failed)
	}
}

// do does one thing and gives what is seen then.
func (d *device) do(what string, with does) seen {
	d.w.Helper()
	d.begin(what, with)
	return d.sees()
}

func (d *device) begin(what string, with does) {
	d.w.Helper()
	line := does{"does": what}
	for k, v := range with {
		line[k] = v
	}
	b, err := json.Marshal(line)
	if err == nil {
		_, err = d.in.Write(append(b, '\n'))
	}
	if err != nil {
		d.w.Fatalf("%s, %s: %v, %s", d.name, what, err, d.text())
	}
}

func (d *device) sees() (s seen) {
	d.w.Helper()
	late := time.AfterFunc(patience, d.kill)
	defer late.Stop()
	line, err := d.out.ReadBytes('\n')
	if err == nil {
		err = json.Unmarshal(line, &s)
	}
	if err != nil {
		d.w.Fatalf("%s: %v, %s%s", d.name, err, line, d.text())
	}
	// What the person saw is looked through for the key too.
	d.w.front.keep("the screen of "+d.name+" ", line)
	return s
}

// compare is what the person does after pairing: they read the words on the
// computer, find the same on this device, and allow it.
func (d *device) compare(c *computer) seen {
	d.w.Helper()
	if s := d.do("computers", nil); s.Error != "" || s.Failed != "" {
		d.w.Fatalf("the computers: %+v", s)
	}
	s := d.do("press", does{"button": "compare", "machine": c.machine})
	if !slices.Equal(s.Words, c.words()) || len(s.Words) != 8 {
		d.w.Fatalf("the words on the device: %q, on the computer: %q; %s%s", s.Words, c.words(), s.Failed, s.Error)
	}
	s = d.do("same", does{"name": c.name, "oneLogin": false})
	if s.Error != "" || s.Failed != "" {
		d.w.Fatalf("allowing: %s%s", s.Error, s.Failed)
	}
	return s
}

// send types the key into the card of the request and sends it.
func (d *device) send(id string) {
	d.w.Helper()
	if s := d.do("card", does{"id": id}); s.Step != "open" {
		d.w.Fatalf("the card has no field: %+v", s)
	}
	if s := d.do("send", does{"key": theKey}); s.Stop != "over" || s.Error != "" || s.Failed != "" {
		d.w.Fatalf("sending: %+v", s)
	}
}

// line is one line of a receipt.
func (s seen) line(name string) string {
	for _, l := range s.Lines {
		if l.Name == name {
			return l.Value
		}
	}
	return ""
}

func (s seen) all() string { return strings.ReplaceAll(fmt.Sprintf("%+v", s), "\n", " ") }
