package sharing

import (
	"net/url"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// PrefixHostKey starts every host key, so a leaked one is recognisable.
const PrefixHostKey = "cz_hk_"

// Host is a share host this server publishes copies to (R25): another
// Cadenza server in Public or Hosted mode, or this one.
type Host struct {
	ID    string
	Owner kernel.OwnerID
	Name  string
	URL   string
	// Key is the host key made on the host for this server. It is the only
	// credential a server ever holds for another (ADR-0022).
	Key              string
	AgentsMayPublish bool
	Publishes        bool
	CreatedAt        time.Time
}

// NewHost checks a host before it is added. Agents may publish there and
// this server publishes by default (R29).
func NewHost(owner kernel.OwnerID, in spec.ShareHostInput, now time.Time) (*Host, error) {
	u, err := HostURL(in.URL)
	if err != nil {
		return nil, err
	}
	h := &Host{ID: kernel.NewID("h"), Owner: owner, URL: u, AgentsMayPublish: true, Publishes: true, CreatedAt: now}
	if err := h.rename(in.Name); err != nil {
		return nil, err
	}
	if err := h.setKey(in.Key); err != nil {
		return nil, err
	}
	return h, nil
}

// Apply changes the settings that are set.
func (h *Host) Apply(in spec.ShareHostSettings) error {
	if in.Name != nil {
		if err := h.rename(*in.Name); err != nil {
			return err
		}
	}
	if in.Key != nil {
		if err := h.setKey(*in.Key); err != nil {
			return err
		}
	}
	if in.AgentsMayPublish != nil {
		h.AgentsMayPublish = *in.AgentsMayPublish
	}
	if in.Publishes != nil {
		h.Publishes = *in.Publishes
	}
	return nil
}

func (h *Host) rename(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		name = defaultHostName(h.URL)
	}
	if err := kernel.CheckText("host name", name, 40); err != nil {
		return err
	}
	h.Name = name
	return nil
}

func (h *Host) setKey(key string) error {
	key = strings.TrimSpace(key)
	if !strings.HasPrefix(key, PrefixHostKey) || len(key) > kernel.MaxIDBytes {
		return kernel.Invalid("that is not a host key").
			WithFix("on the host, open Settings → Sources → Host keys, make one, and paste it here (it starts with %s)", PrefixHostKey)
	}
	h.Key = key
	return nil
}

// HostURL checks a host's address: http(s), no path beyond "/", no query.
func HostURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", kernel.Invalid("%q is not a server address", raw).WithFix("use the address you open Cadenza at, like https://cadenza.example.com")
	}
	return u.Scheme + "://" + u.Host, nil
}

// defaultHostName is the second-level label of the address (R89):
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

// HostKey lets another server publish copies to its owner's account here
// and change only the copies it made (threat model T11).
type HostKey struct {
	ID         string
	Owner      kernel.OwnerID
	Label      string
	KeyHash    string
	CreatedAt  time.Time
	LastUsedAt time.Time
}

// NewHostKey makes a key and returns it with the secret, shown once.
func NewHostKey(owner kernel.OwnerID, label string, now time.Time) (*HostKey, string, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		label = "Another server"
	}
	if err := kernel.CheckText("label", label, 80); err != nil {
		return nil, "", err
	}
	secret := kernel.NewSecret(PrefixHostKey)
	return &HostKey{ID: kernel.NewID("hk"), Owner: owner, Label: label, KeyHash: kernel.HashSecret(secret), CreatedAt: now}, secret, nil
}
