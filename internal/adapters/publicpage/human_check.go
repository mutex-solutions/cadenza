package publicpage

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/ipkey"
)

const turnstileOrigin = "https://challenges.cloudflare.com"

// invitesPerMinute is how many invite sign-ups one client address may send
// a minute, and how often it may stop invites: enough for a person, and few
// outbound human checks.
const invitesPerMinute = 5

// humanSiteKey is the invite form's Turnstile site key, or "" when the check
// is off: not configured, or the server is in Local mode.
func (p *Pages) humanSiteKey() string {
	if p.d.Human == nil || (p.d.Accounts != nil && !p.d.Accounts.Public()) {
		return ""
	}
	return p.d.Human.SiteKey()
}

// humanFailed answers a failed check: Cloudflare unreachable is a 503 to
// retry, never a claim the person failed it.
func (p *Pages) humanFailed(w http.ResponseWriter, err error) {
	if kernel.Is(err, kernel.KindUnavailable) {
		p.render(w, http.StatusServiceUnavailable, view{Title: "Try again in a minute",
			Message: "Can't verify you're human right now. Go back and send the form again in a minute."})
		return
	}
	p.render(w, http.StatusForbidden, view{Title: "Couldn't verify you're human",
		Message: "Go back, let the check on the invite page finish, and send it again."})
}

func (p *Pages) clientIP(r *http.Request) string {
	if p.d.ClientIP != nil {
		return p.d.ClientIP(r)
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

func (p *Pages) now() time.Time {
	if p.d.Clock != nil {
		return p.d.Clock.Now()
	}
	return time.Now()
}

// rateLimit counts requests per client address in one-minute windows. One
// server process serves the pages, so memory is enough; expired windows are
// dropped as it goes, never live ones.
type rateLimit struct {
	mu    sync.Mutex
	limit int
	seen  map[string]window
	swept time.Time
}

type window struct {
	start time.Time
	n     int
}

func newRateLimit(limit int) *rateLimit { return &rateLimit{limit: limit, seen: map[string]window{}} }

// wait counts one request from ip and returns 0 when it is within the
// limit, or else how long until ip's window starts afresh.
func (l *rateLimit) wait(ip string, now time.Time) time.Duration {
	key := ipkey.Key(ip)
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.seen[key]
	if now.Sub(w.start) >= time.Minute {
		w = window{start: now}
	}
	w.n++
	l.seen[key] = w
	// At most once a minute, so a flood of new addresses can't make every
	// request walk the whole table.
	if len(l.seen) > 10000 && now.Sub(l.swept) >= time.Minute {
		l.swept = now
		for k, v := range l.seen {
			if now.Sub(v.start) >= time.Minute {
				delete(l.seen, k)
			}
		}
	}
	if w.n <= l.limit {
		return 0
	}
	return max(w.start.Add(time.Minute).Sub(now), time.Second)
}
