package sharingdomain

import (
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Host is a share host this server publishes copies to: another Cadenza
// server in Public or Hosted mode, or this one.
type Host struct {
	ID    string
	Owner kernel.OwnerID
	Name  string
	URL   string
	// Key is the host key made on the host for this server. It is the only
	// credential a server ever holds for another.
	Key              string
	AgentsMayPublish bool
	Publishes        bool
	// PublishNotice: agents could publish here before that covered all they
	// can read, and the owner has not been told yet.
	PublishNotice bool
	CreatedAt     time.Time
}

// HostChange is a change to a host's settings; nil fields stay as they are.
type HostChange struct {
	Name             *string
	AgentsMayPublish *bool
	Publishes        *bool
	Key              *string
}

// NewHost checks a host before it is added. Agents may publish there and
// this server publishes by default. An empty name is taken from the
// address. allowLoopback permits plain http for a host on this computer.
func NewHost(owner kernel.OwnerID, name, rawURL, key string, now time.Time, allowLoopback bool) (*Host, error) {
	u, err := HostURL(rawURL, allowLoopback)
	if err != nil {
		return nil, err
	}
	h := &Host{ID: kernel.NewID("h"), Owner: owner, URL: u, AgentsMayPublish: true, Publishes: true, CreatedAt: now}
	if err := h.rename(name); err != nil {
		return nil, err
	}
	if err := h.setKey(key); err != nil {
		return nil, err
	}
	return h, nil
}

// Apply changes the settings that are set. Another key may belong to another
// account there, so it makes this another connection, with an id of its own:
// what was chosen for the old one doesn't go out over it.
func (h *Host) Apply(c HostChange) error {
	if c.Name != nil {
		if err := h.rename(*c.Name); err != nil {
			return err
		}
	}
	if c.Key != nil {
		was := h.Key
		if err := h.setKey(*c.Key); err != nil {
			return err
		}
		if h.Key != was {
			h.ID = kernel.NewID("h")
		}
	}
	if c.AgentsMayPublish != nil {
		h.AgentsMayPublish = *c.AgentsMayPublish
	}
	if c.Publishes != nil {
		h.Publishes = *c.Publishes
	}
	return nil
}

// Named reports whether an agent's name for a host means this one: its
// name (any case), address or id. A name written with signs nobody sees, as
// it may once have been kept, still finds its host.
func (h *Host) Named(name string) bool {
	return strings.EqualFold(h.Name, name) || h.URL == name || h.ID == name ||
		strings.EqualFold(h.Name, seenName(name))
}

// ShownHostName is a host's name on one line and without signs nobody sees,
// or a name made from its address when nothing is left.
func ShownHostName(name, url string) string {
	if name = seenName(name); name != "" || url == "" {
		return name
	}
	return seenName(defaultHostName(url))
}

// seenName is a name another server may have chosen, as people see it.
func seenName(name string) string { return kernel.CleanName(kernel.SeenSigns(name)) }

func (h *Host) rename(name string) error {
	name = ShownHostName(name, h.URL)
	if err := kernel.CheckChars("host name", name, 40); err != nil {
		return err
	}
	h.Name = name
	return nil
}

func (h *Host) setKey(key string) error {
	key = strings.TrimSpace(key)
	if !strings.HasPrefix(key, PrefixHostKey) || len(key) > kernel.MaxIDBytes {
		return kernel.Invalid("that is not a host key").
			WithFix("sources connect by code now: open Settings → Sharing here and connect it there")
	}
	h.Key = key
	return nil
}

// HostURL checks a host's address: https, no path beyond "/", no query.
// Plain http is allowed only for a loopback address when allowLoopback is
// set (tests and trials with every server on one machine).
func HostURL(raw string, allowLoopback bool) (string, error) {
	if len(raw) > 300 {
		return "", kernel.Invalid("the server address is longer than 300 bytes").WithFix("use a shorter server address")
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", invalidHostURL(raw)
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !allowLoopback || !loopbackHost(u.Hostname()) {
			return "", invalidHostURL(raw)
		}
	default:
		return "", invalidHostURL(raw)
	}
	return u.Scheme + "://" + u.Host, nil
}

func invalidHostURL(raw string) error {
	return kernel.Invalid("%q is not a server address", raw).WithFix("use the address you open Cadenza at, like https://cadenza.example.com")
}

func loopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// defaultHostName is the second-level label of the address:
// cadenza.mutex.solutions is "Mutex".
func defaultHostName(u string) string {
	host := strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	if i := strings.IndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	parts := strings.Split(host, ".")
	label := parts[0]
	if len(parts) >= 2 {
		label = parts[len(parts)-2]
	}
	if label == "" {
		return "Host"
	}
	return strings.ToUpper(label[:1]) + label[1:]
}
