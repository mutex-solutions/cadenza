package cli

import (
	"net/url"
	"os/exec"
)

// approveLink is the app page that approves a pairing, with the code and the
// machine's name filled in, so the owner only presses Approve.
func approveLink(server, code, name string) string {
	q := url.Values{"pair": {code}}
	if name != "" {
		q.Set("name", name)
	}
	return server + "/machines?" + q.Encode()
}

// desktopOpener returns a function that opens a link in the desktop browser,
// or nil when there is no desktop to open it on (SSH sessions, servers, CI).
func desktopOpener(goos string, getenv func(string) string) func(string) error {
	if getenv("CI") != "" || getenv("SSH_CONNECTION") != "" {
		return nil
	}
	var name string
	var args []string
	switch goos {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler"}
	case "linux", "freebsd", "openbsd", "netbsd":
		if getenv("DISPLAY") == "" && getenv("WAYLAND_DISPLAY") == "" {
			return nil
		}
		name = "xdg-open"
	default:
		return nil
	}
	return func(link string) error {
		cmd := exec.Command(name, append(args, link)...) //nolint:gosec // name is a fixed opener per OS; the link is one argument, never a shell
		if err := cmd.Start(); err != nil {
			return err
		}
		go cmd.Wait() //nolint:errcheck // the browser keeps running; nothing to report
		return nil
	}
}
