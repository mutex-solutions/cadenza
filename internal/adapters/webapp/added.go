package webapp

import (
	"net"
	"net/http"
	"strings"
)

// sourcesCookie names the servers added in this browser and where each keeps
// its files, as origins: address+files|address. The web app writes it
// (client/apps/web/src/features/sources/pictures.ts), for only the browser
// has the list and the policy goes out with the page. Browsers share cookies
// between the ports of a host, so the name ends in the port, if the address
// has one: cadenza_sources_7380.
const sourcesCookie = "cadenza_sources"

// maxAdded bounds the origins a cookie adds to the policy.
const maxAdded = 40

// maxSources is the longest list the web app can write: browsers keep no
// cookie of more than 4096 bytes, its name included.
const maxSources = 4096

// AddedServers are the origins the request's browser may load pictures and
// video from for the servers added in it. Anything that is not a plain
// origin (https, or http on this computer) is left out.
func AddedServers(r *http.Request) []string {
	name := sourcesCookie
	if _, port, err := net.SplitHostPort(r.Host); err == nil {
		name += "_" + port
	}
	c, err := r.Cookie(name)
	if err != nil || len(c.Value) > maxSources {
		return nil
	}
	var out []string
	for v := range strings.FieldsFuncSeq(c.Value, func(r rune) bool { return r == '|' || r == '+' }) {
		if o, err := siteOrigin(sourcesCookie, v); err == nil && o != "" {
			if out = append(out, o); len(out) == maxAdded {
				break
			}
		}
	}
	return out
}
