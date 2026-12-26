package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// options are the programs and the size of one rehearsal.
type options struct {
	release           string // the released version, such as v0.3.6
	oldServer, oldCLI string // the released programs
	newServer, newCLI string // the commit's
	mockdata          string // the release's own tools/mockdata
	tab               string // the script that keeps an old web app open; empty: not tried
	oldEditor         string // the release's canvas editor, without its screen
	editors           string // the script that writes with it
	dir               string
	dumps             string // where to keep what a server that did not stop was doing
	artifacts         int
	onlyKills         bool
	pg                *postgres
}

// run is one rehearsal on one database engine.
type run struct {
	*client
	options
	host  host
	site  site
	mail  *postbox
	relay *relay

	people []*person
	phones []phone
	links  []publicLink
	drafts []draft
	notes  []*note
	// signedIn is when the first of the people signed in.
	signedIn time.Time
	// upgraded is when the new server started on the used data.
	upgraded time.Time
	written  map[*person][]string // every text of a note, which no upgrade may lose
	editing  map[string]bool      // session and artifact, where the owner lets an agent edit
	deleted  []deleted
	open     []question // asked before, answered after the upgrade
	// waiting are replies the owner sent that no agent has picked up.
	waiting  map[string]*agent
	cli      *computer
	share    agentShare
	marks    []mark // words that are only inside one artifact
	blocking blocking
	lost     []lostAnswer
	closed   []publicLink // removed, taken down or switched off after the upgrade
	team     *team
	invited  invite        // from before, not claimed yet
	paired   byte          // computers so far
	busy     time.Duration // how long SQLite is held inside a migration

	original, shareLink string // shared after the upgrade, closed after a second backup
}

// publicLink is a public page made before the upgrade.
type publicLink struct {
	id        string // the copy
	url, text string
	live      bool
	follows   string // the artifact whose new versions it shows
	owner     *person
}

type draft struct {
	who            *person
	id, title      string
	body, artifact string
}

type deleted struct {
	who      *person
	id, text string
}

type question struct {
	who    *person
	agent  *agent
	id     string
	choice string
	thread string
}

// agentShare is an agent's request to publish that waits for its owner, and
// work of the same agent whose request got a no.
type agentShare struct {
	who         *person
	agent       *agent
	id, request string
	refused     string
}

const ownerPassword = "rehearsal owner, not a secret"

func newRun(ctx context.Context, o options, r *report) (*run, error) {
	port, smtp, err := freePorts()
	if err != nil {
		return nil, err
	}
	rl, err := openRelay()
	if err != nil {
		return nil, err
	}
	name := "rehearsal_live"
	s, err := newSite(ctx, o.dir, name, o.pg)
	if err != nil {
		return nil, err
	}
	h := host{port: port, smtp: smtp, relay: rl.url, dumps: o.dumps}
	return &run{client: newClient(h.url(), r, o.release), options: o, host: h, site: s, relay: rl, waiting: map[string]*agent{},
		written: map[*person][]string{}, editing: map[string]bool{}, busy: firstBusy}, nil
}

func (r *run) close() {
	if r.mail != nil {
		r.mail.close()
	}
	r.relay.close()
}

// freePorts are one for the server and one for the mail sink, taken below
// the range outgoing connections use.
func freePorts() (int, string, error) {
	var free []int
	for p := 20000 + rand.IntN(10000); p < 32000 && len(free) < 2; p++ { //nolint:gosec // any port will do
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err != nil {
			continue
		}
		l.Close()
		free = append(free, p)
	}
	if len(free) < 2 {
		return 0, "", fmt.Errorf("no two free ports")
	}
	return free[0], fmt.Sprintf("127.0.0.1:%d", free[1]), nil
}

// seedWorld fills the server with the release's own mock world and signs its people in.
func (r *run) seedWorld(ctx context.Context) error {
	ids := filepath.Join(r.site.dir, "ids.json")
	//nolint:gosec // our own program
	cmd := exec.CommandContext(ctx, r.mockdata, "seed", "--server", r.host.url(), "--world", "default", "--password", ownerPassword,
		"--ids", ids, "--work", filepath.Join(r.site.dir, "world"), "--smtp-listen", r.host.smtp)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("mockdata: %w: %s", err, clip(string(out), 800))
	}
	b, err := os.ReadFile(ids)
	if err != nil {
		return err
	}
	var world obj
	if err := json.Unmarshal(b, &world); err != nil {
		return err
	}
	if skipped, _ := world["skipped"].([]any); len(skipped) > 0 {
		r.report.problem("the mock world left out: %v", skipped)
	}
	if r.mail, err = openPostbox(r.host.smtp); err != nil {
		return err
	}
	r.signedIn = time.Now()
	owner := &person{key: "owner", handle: "long"}
	owner.token = r.do(ctx, "", "POST", "/auth/login", obj{"password": ownerPassword}).str("token")
	owner.email = r.do(ctx, owner.token, "GET", "/me", nil).str("email")
	r.people = []*person{owner}
	for _, m := range []struct{ handle, email string }{{"mai", "mai@mutex.solutions"}, {"alex", "alex@mutex.solutions"}} {
		who := &person{key: m.handle, handle: m.handle, email: m.email}
		if who.token, err = r.signInByEmail(ctx, m.email); err != nil {
			return err
		}
		r.people = append(r.people, who)
	}
	return nil
}
