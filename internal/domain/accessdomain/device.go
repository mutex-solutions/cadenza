package accessdomain

import (
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Device kinds.
const (
	DeviceBrowser = "browser"
	DeviceApp     = "app"
)

// Sign-in lifetimes (R51, R52).
const (
	// SSOIdle ends a device signed in with SSO after this long unused.
	SSOIdle = 12 * time.Hour
	// AppAccessTTL is an app's access token; it renews with a refresh token.
	AppAccessTTL = 15 * time.Minute
	// AppRefreshTTL is how long an app stays signed in without opening.
	AppRefreshTTL = 30 * 24 * time.Hour
	// SSOMaxAge is the longest a device signed in with SSO stays signed in,
	// renewals included: the provider is asked again after it, so a person
	// removed there loses access (T7).
	SSOMaxAge = 7 * 24 * time.Hour
)

// ParentWebSession starts a device's Parent when it was signed in from a
// Local-mode web session; the session's token hash follows.
const ParentWebSession = "ws:"


// Device is a browser or phone where someone is signed in (words.md). Its
// token is a browser's session cookie or an app's access token.
type Device struct {
	ID             string
	Account        kernel.OwnerID
	Kind           string
	Name           string
	Where          string
	Method         string
	TokenHash      string
	TokenExpiresAt time.Time
	CreatedAt      time.Time
	LastUsedAt     time.Time
	ExpiresAt      time.Time
	// Idle, when set, ends the device after that long unused.
	Idle    time.Duration
	EndedAt *time.Time
	// Parent is the sign-in an app device was handed from: a device ID, or
	// ParentWebSession and a session hash. The app is signed out with it.
	Parent string
}

// Until is the latest a device created at created may stay signed in,
// however often it renews: wanted, or less for a device signed in with SSO.
func Until(sso bool, created, wanted time.Time) time.Time {
	if sso {
		if limit := created.Add(SSOMaxAge); limit.Before(wanted) {
			return limit
		}
	}
	return wanted
}

// Check returns why the device's token no longer signs in at now, or nil.
func (d *Device) Check(now time.Time) error {
	switch {
	case d.EndedAt != nil:
		return kernel.Unauthorized("this device was signed out").WithFix("sign in again")
	case !now.Before(d.ExpiresAt):
		return kernel.Unauthorized("your sign-in expired").WithFix("sign in again")
	case d.Idle > 0 && now.Sub(d.LastUsedAt) >= d.Idle:
		return kernel.Unauthorized("you were signed out after a while without use").WithFix("sign in again")
	case !now.Before(d.TokenExpiresAt):
		return kernel.Unauthorized("the access token expired").WithFix("renew it with the refresh token")
	}
	return nil
}

// SignedIn reports whether the device is still signed in at now. An app
// whose access token ran out is: it renews with its refresh token.
func (d *Device) SignedIn(now time.Time) bool {
	return d.EndedAt == nil && now.Before(d.ExpiresAt) && (d.Idle == 0 || now.Sub(d.LastUsedAt) < d.Idle)
}

// uaLabel is a label and the User-Agent fragments that mean it.
type uaLabel struct {
	label string
	marks []string
}

// Checked in order: Edge and Chrome say "Safari" too, Chrome says "Linux" on Android.
var (
	uaBrowsers = []uaLabel{{"Edge", []string{"Edg/", "Edge"}}, {"Firefox", []string{"Firefox/"}},
		{"Chrome", []string{"Chrome/", "CriOS"}}, {"Safari", []string{"Safari/"}}}
	uaSystems = []uaLabel{{"Android", []string{"Android"}}, {"iOS", []string{"iPhone", "iPad"}},
		{"macOS", []string{"Mac OS X", "Macintosh"}}, {"Windows", []string{"Windows"}}, {"Linux", []string{"Linux"}}}
)

// DeviceName names a device from its browser's User-Agent, e.g. "Chrome on
// Linux". It is a label for the devices list, not a security check.
func DeviceName(userAgent string) string {
	browser, system := firstLabel(userAgent, uaBrowsers), firstLabel(userAgent, uaSystems)
	switch {
	case browser != "" && system != "":
		return browser + " on " + system
	case browser != "":
		return browser
	case system != "":
		return "Browser on " + system
	}
	return "Browser"
}

func firstLabel(ua string, labels []uaLabel) string {
	for _, l := range labels {
		for _, m := range l.marks {
			if strings.Contains(ua, m) {
				return l.label
			}
		}
	}
	return ""
}
