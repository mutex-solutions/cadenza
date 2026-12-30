package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/prepare"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// pollEvery is how often login checks whether the owner approved the code.
const pollEvery = 2 * time.Second

func cmdLogin(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("login", args)
	if err != nil {
		return err
	}
	if len(f.pos) != 1 {
		return kernel.Invalid("login needs the address of a Cadenza server").WithFix("%s", loginExamples)
	}
	server := normalizeServer(withScheme(f.pos[0]))
	if u, err := url.Parse(server); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return kernel.Invalid("%q is not a server address", f.pos[0]).WithFix("%s", loginExamples)
	}
	// The console key goes only to a server on this computer.
	if u, _ := url.Parse(server); f.str("console-key") != "" && !isLoopback(u.Hostname()) {
		return kernel.Invalid("--console-key works only with a server on this computer, not %s", server).
			WithFix("use http://localhost:<port>, or pair with `cadenza login %s` and approve it", server)
	}
	dir, err := a.configDir()
	if err != nil {
		return err
	}
	if _, err := readConfigFile(dir); err != nil {
		return errConfigDamaged(dir) // before anyone approves a code for nothing
	}
	var v spec.Version
	if err := a.do(ctx, server, "version", nil, nil, "", nil, &v); err != nil {
		if kernel.Is(err, kernel.KindUnavailable) {
			return kernel.Unavailable("no Cadenza server answers at %s", server).
				WithFix("check the address: your server prints it when it starts (cadenza-server address shows it again), and a server on your network needs this computer on the same network")
		}
		return err
	}
	if v.API != spec.APIVersion {
		return kernel.Conflict("the server speaks API v%d; this cadenza speaks v%d", v.API, spec.APIVersion).WithFix("install the cadenza that matches the server")
	}
	name := orDefault(f.str("name"), a.Hostname)
	if f.str("console-key") != "" {
		return loginLocal(ctx, a, server, name, v, f)
	}
	var start spec.PairStartOutput
	if err := a.do(ctx, server, "pair-start", nil, nil, "", spec.PairStartInput{Hostname: name}, &start); err != nil {
		return err
	}
	link := approveLink(server, start.Code, name)
	a.tell("\n  Pairing code: %s\n\n%s", oneLine(start.Code), asWritten(approveSteps(server, name, link)))
	if a.OpenURL != nil && !f.bool("no-browser") && a.OpenURL(link) == nil {
		a.tell("  Opened it in your browser.\n")
	}
	a.tell("  Waiting for approval (the code works for 10 minutes)…\n\n")
	limited := 0
	for {
		var poll spec.PairPollOutput
		err := a.do(ctx, server, "pair-poll", map[string]string{"id": start.PairID}, nil, "", spec.PairPollInput{Secret: start.Secret}, &poll)
		if wait, ok := pollBackoff(err, &limited); ok {
			if err := a.Sleep(ctx, wait); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		switch poll.Status {
		case spec.PairApproved:
			return paired(a, server, poll)
		case spec.PairExpired:
			return kernel.Conflict("the pairing code expired").WithFix("run `cadenza login %s` again", server)
		}
		if err := a.Sleep(ctx, pollEvery); err != nil {
			return err
		}
	}
}

// paired saves the machine key the server handed over and says so.
func paired(a *App, server string, poll spec.PairPollOutput) error {
	if err := a.saveConfig(&Config{Server: server, MachineID: poll.MachineID, MachineName: poll.MachineName}, poll.MachineKey); err != nil {
		return err
	}
	return a.print(map[string]string{"paired": poll.MachineName, "server": server,
		"next": "run `cadenza setup` to teach your agents to use Cadenza"})
}

// setupWaitPolls bounds how long a local login waits for first-run setup:
// 15 minutes at pollEvery.
const setupWaitPolls = int(15 * time.Minute / pollEvery)

// loginLocal pairs the CLI on the server's own computer with no approval
// step: it starts a pairing and approves it with the server's console key,
// read from the server's data folder. The key never leaves this computer:
// cmdLogin sends it only to localhost, and it works only in Local mode.
func loginLocal(ctx context.Context, a *App, server, name string, v spec.Version, f *flags) error {
	keyFile := f.str("console-key")
	b, err := os.ReadFile(keyFile)
	if err != nil {
		return kernel.Invalid("can't read the console key %s: %v", keyFile, err).
			WithFix("run this as the account that runs the server, with the console.key from its data folder")
	}
	key := strings.TrimSpace(string(b))
	if key == "" || strings.ContainsAny(key, "\r\n") {
		return kernel.Invalid("%s is not a console key", keyFile).WithFix("name the console.key file in the server's data folder")
	}
	if v.SetupNeeded {
		if f.bool("no-wait") {
			again := "run this again"
			if word, ok := prepare.QuotePath(a.Self.GOOS, keyFile); ok {
				again = "run `cadenza login " + server + " --console-key " + word + "`"
			}
			return kernel.Conflict("the server at %s is not set up yet", server).
				WithFix("open %s on this computer, %s, then %s", server, setupSteps(v), again)
		}
		if err := waitForSetup(ctx, a, server, setupSteps(v), f.bool("no-browser")); err != nil {
			return err
		}
	}
	var start spec.PairStartOutput
	if err := a.do(ctx, server, "pair-start", nil, nil, "", spec.PairStartInput{Hostname: name}, &start); err != nil {
		return err
	}
	if err := a.do(ctx, server, "pair-approve", nil, nil, key, spec.PairApproveInput{Code: start.Code, Name: name}, nil); err != nil {
		return err
	}
	var poll spec.PairPollOutput
	if err := a.do(ctx, server, "pair-poll", map[string]string{"id": start.PairID}, nil, "", spec.PairPollInput{Secret: start.Secret}, &poll); err != nil {
		return err
	}
	if poll.Status != spec.PairApproved {
		return kernel.Conflict("the server did not approve the pairing (%s)", poll.Status).WithFix("run `cadenza login %s` and approve it", server)
	}
	a.tell("  Paired with the server on this computer; no approval needed.\n")
	return paired(a, server, poll)
}

// setupSteps is what the person does on the server's setup page.
func setupSteps(v spec.Version) string {
	if v.SetupTokenNeeded {
		return "enter the setup token (`cadenza-server address` shows it) and choose a password"
	}
	return "choose a password"
}

// waitForSetup waits until the server has an owner, opening its setup page
// in the browser unless noBrowser.
func waitForSetup(ctx context.Context, a *App, server, steps string, noBrowser bool) error {
	a.tell("\n  The server has no owner yet. Open %s on this computer: %s.\n"+
		"  This CLI pairs itself as soon as you do. (Ctrl-C to stop.)\n", server, steps)
	if a.OpenURL != nil && !noBrowser && a.OpenURL(server) == nil {
		a.tell("  Opened it in your browser.\n")
	}
	for range setupWaitPolls {
		if err := a.Sleep(ctx, pollEvery); err != nil {
			return err
		}
		var v spec.Version
		if err := a.do(ctx, server, "version", nil, nil, "", nil, &v); err != nil {
			return err
		}
		if !v.SetupNeeded {
			return nil
		}
	}
	return kernel.Conflict("the server at %s is still not set up", server).
		WithFix("open %s on this computer, %s, then run this command again", server, steps)
}

// approveSteps tells the person how to approve this CLI. A browser signed in
// at one address of a server is signed out at another, so away from the
// server's own computer the code typed into a signed-in browser comes first.
func approveSteps(server, name, link string) string {
	name, link = oneLine(name), oneLine(link)
	if onThisComputer(server) {
		return fmt.Sprintf("  Approve this computer: open %s\n  and press Approve (or enter the code in Settings → Devices → CLIs).\n", link)
	}
	return fmt.Sprintf("  Approve this computer in a browser already signed in to Cadenza: Settings → Devices →\n"+
		"  Pair a CLI, then enter the code and the name %s.\n  Or open %s\n", name, link)
}

// loginExamples is the fix for a missing or unreadable address.
const loginExamples = "cadenza login cadenza.mutex.solutions for Cadenza Hosted, or your own server's address, " +
	"e.g. cadenza login http://192.168.1.20:24817 (the server prints it when it starts)"

// withScheme adds the scheme a person left out: http for this computer and
// the local network, where servers have no certificate, https otherwise
// (Cadenza Hosted and other public servers).
func withScheme(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" || strings.Contains(addr, "://") {
		return addr
	}
	host := addr
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if h, port, err := net.SplitHostPort(host); err == nil {
		// A direct Tailscale port speaks HTTP. Serve normally uses HTTPS on 443.
		if port != "" && port != "443" && strings.HasSuffix(strings.ToLower(h), ".ts.net") {
			return "http://" + addr
		}
		host = h
	}
	if localHost(strings.Trim(host, "[]")) {
		return "http://" + addr
	}
	return "https://" + addr
}

// localHost is a name or address on this computer or the local network.
func localHost(host string) bool {
	host = strings.ToLower(host)
	if host == "localhost" || strings.HasSuffix(host, ".local") || !strings.Contains(host, ".") && !strings.Contains(host, ":") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip))
}

// onThisComputer reports whether server is a loopback address, where the
// browser that set the server up is signed in.
func onThisComputer(server string) bool {
	u, err := url.Parse(server)
	return err == nil && isLoopback(u.Hostname())
}

func cmdLogout(_ context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("logout", args)
	if err != nil {
		return err
	}
	// --server or --session would read as "only this one", and logout
	// forgets them all.
	for name := range f.values {
		return kernel.Invalid("logout takes no --%s: it forgets every server and session at once", name).
			WithFix("run `cadenza logout` alone to forget them all")
	}
	if len(f.pos) > 0 {
		return kernel.Invalid("logout takes no arguments, got %q", f.pos[0]).
			WithFix("run `cadenza logout` alone to forget every server")
	}
	dir, err := a.configDir()
	if err != nil {
		return err
	}
	for _, p := range []string{"config.json", "machine.key"} {
		if err := os.Remove(filepath.Join(dir, p)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	for _, sub := range []string{"sessions", "keys"} {
		if err := os.RemoveAll(filepath.Join(dir, sub)); err != nil {
			return err
		}
	}
	if err := forgetKeys(dir); err != nil {
		return err
	}
	return a.print(map[string]string{"logged_out": dir, "note": "remove this CLI in Settings → Devices too, so its key stops working on the server"})
}

// maxLimitedPolls is how many rate-limited polls in a row login waits out
// before it gives up.
const maxLimitedPolls = 5

// pollBackoff says how long to wait when err is a rate limit, as the
// server's Retry-After says, and false for any other answer or once
// maxLimitedPolls limits came in a row: the poll never hammers a limit.
func pollBackoff(err error, limited *int) (time.Duration, bool) {
	var ke *kernel.Error
	if !errors.As(err, &ke) || ke.Kind != kernel.KindRateLimited {
		*limited = 0
		return 0, false
	}
	*limited++
	if *limited > maxLimitedPolls {
		return 0, false
	}
	return max(ke.RetryAfter, pollEvery), true
}
