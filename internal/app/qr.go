package app

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/pkg/linkbase"
	"rsc.io/qr"
)

// AddSourceLink is the app link a phone's camera opens: the Cadenza app's
// Add a source, with the address filled in.
func AddSourceLink(serverURL string) string {
	return "cadenza://add-source?url=" + url.QueryEscape(serverURL)
}

// qrSVG draws text as a QR code, one square per module, with a quiet zone.
func qrSVG(text string) ([]byte, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, err
	}
	n, q := code.Size, 4
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="100%%" height="100%%" fill="#fff"/><path fill="#000" d="`, n+2*q, n+2*q)
	for y := range n {
		for x := range n {
			if code.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+q, y+q)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return []byte(b.String()), nil
}

// serveQR answers GET /api/v1/server/qr.svg?url=…: the add-source link for one
// of this server's own addresses, or the private one the request came to, as
// a QR code for Settings to show. It refuses any other address, so the
// server isn't a QR service for strangers.
func (s *Server) serveQR(w http.ResponseWriter, r *http.Request) {
	want := r.URL.Query().Get("url")
	addrs, _ := s.cfg.Addresses(linkbase.FromRequest(r, s.cfg.TrustedProxies))
	for _, a := range addrs {
		if a.URL == want {
			svg, err := qrSVG(AddSourceLink(want))
			if err != nil {
				http.Error(w, "could not draw the code", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(svg) //nolint:gosec // drawn by qrSVG from one of this server's own addresses
			return
		}
	}
	http.Error(w, "not one of this server's addresses", http.StatusNotFound)
}

// printQR draws text as a QR code in a terminal, two rows per line with half
// blocks, dark on light so phone cameras read it in light and dark terminals.
func printQR(w io.Writer, text string) {
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		return
	}
	n, q := code.Size, 2
	black := func(x, y int) bool { return x >= 0 && y >= 0 && x < n && y < n && code.Black(x, y) }
	start, end := "  ", ""
	if terminal(w) {
		start, end = "  \x1b[30;47m", "\x1b[0m"
	}
	for y := -q; y < n+q; y += 2 {
		var b strings.Builder
		b.WriteString(start)
		for x := -q; x < n+q; x++ {
			top, bot := black(x, y), black(x, y+1)
			switch {
			case top && bot:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bot:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		b.WriteString(end)
		fmt.Fprintln(w, b.String())
	}
}

// PrintAddresses is the startup banner: every address the server answers
// on, the setup token while it has no owner, the line that pairs a CLI and
// the QR code for the phone. `cadenza-server address` prints it again, also
// for a server not started yet (running false).
func PrintAddresses(w io.Writer, c Config, setupToken string, running bool) {
	addrs, discovery := c.Addresses("")
	if discovery == nil {
		return
	}
	labels := map[string]string{"public": "public", "lan": "on this network", "mdns": "on this network, by name",
		"vpn": "on your VPN", "this_computer": "on this computer"}
	if running {
		fmt.Fprintln(w, "\nCadenza is running. Open it at:")
	} else {
		fmt.Fprintln(w, "\nCadenza is not running yet. Once it is, open it at:")
	}
	phone := ""
	for _, a := range addrs {
		fmt.Fprintf(w, "  %-42s %s\n", a.URL, labels[a.Kind])
		if phone == "" && (a.Kind == "lan" || a.Kind == "public" || a.Kind == "vpn") {
			phone = a.URL
		}
	}
	if len(addrs) == 0 {
		fmt.Fprintf(w, "  %-42s %s\n  %-42s %s\n", "http://localhost:<port>", labels["this_computer"],
			"http://<this computer's address>:<port>", labels["lan"])
		fmt.Fprintln(w, "<port> is the port you published for the container, as in -p <port>:"+c.listenPort()+".")
	}
	if discovery.On {
		fmt.Fprintln(w, "\nLAN discovery is on. Phones on the same Wi-Fi (same subnet) can find this server.")
	} else {
		fmt.Fprintln(w, "\nLAN discovery is off.", discovery.Reason)
	}
	printSetup(w, c, setupToken, running)
	printPairing(w, c, phone)
	fmt.Fprintln(w)
}

// printPairing shows the line that pairs a CLI and the QR code for a phone,
// or, for a container that doesn't know the computer's address, how to tell it.
func printPairing(w io.Writer, c Config, phone string) {
	if phone != "" {
		fmt.Fprintf(w, "\nPair a CLI on another computer (CLI installer: install.sh):\n  cadenza login %s\n", phone)
	}
	if phone != "" && c.Local() {
		fmt.Fprintf(w, "\nOn your phone, scan this to add %s in the Cadenza app:\n", phone)
		printQR(w, AddSourceLink(phone))
	}
	if phone != "" || c.ownInterfaces() {
		return
	}
	port := "<port>"
	if u, err := url.Parse(c.thisComputer(c.listenPort())); err == nil && u.Port() != "" {
		port = u.Port()
	}
	fmt.Fprintf(w, "\nTo see the line that pairs a CLI and the QR code for a phone here, start the container with:\n"+
		"  -e CADENZA_PUBLIC_URL=http://<this computer's address>:%s\n"+
		"With Docker Compose, set CADENZA_PUBLIC_URL in .env instead.\n", port)
}

// printSetup says how a new server gets its password. Without the setup
// token that works only from the server's own computer, which a browser in
// front of a container's published port never is.
func printSetup(w io.Writer, c Config, setupToken string, running bool) {
	here := c.ownInterfaces()
	switch {
	case !running && here:
		fmt.Fprintln(w, "\nNew server? Set your password: on this computer open the localhost address; from another\ncomputer you need the setup token. Once the server runs, cadenza-server address shows it.")
	case !running:
		fmt.Fprintln(w, "\nNew server? Set your password with the setup token. Once the server runs, cadenza-server address shows it.")
	}
	switch {
	case setupToken == "":
	case here:
		fmt.Fprintf(w, "\nFirst time: set your password. On this computer open the localhost address;\nfrom another computer, paste this setup token when asked:\n  %s\n", setupToken)
	default:
		fmt.Fprintf(w, "\nFirst time: set your password. Paste this setup token when asked:\n  %s\n", setupToken)
	}
}

// listenPort is the port the server listens on.
func (c Config) listenPort() string {
	_, port, _ := net.SplitHostPort(c.Addr)
	return port
}
