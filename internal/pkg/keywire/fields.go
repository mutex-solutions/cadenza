// A plan describes one program mapping or one checked page, never both.

package keywire

import (
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Field and site limits are bytes; deadlines are seconds.
const (
	MaxFields        = 8
	MaxLabel         = 64 // as long as a name: a key alone is labelled with its own
	MaxSite          = 300
	AnswerSeconds    = 600
	OTPAnswerSeconds = 120
	OTPUseSeconds    = 15
)

var (
	sitePattern = regexp.MustCompile(`^(https?)://([a-z0-9.-]+|\[[a-f0-9:]+\])(?::([1-9][0-9]{0,4}))?$`)
	placeID     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	hostLabel   = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	numericEnd  = regexp.MustCompile(`^(?:[0-9]+|0x[0-9a-f]*)$`)
)

// CanonicalSite accepts a literal ASCII origin, not a URL to normalize.
func CanonicalSite(site string) bool {
	if len(site) > MaxSite {
		return false
	}
	parts := sitePattern.FindStringSubmatch(site)
	if parts == nil {
		return false
	}
	scheme, host, port := parts[1], parts[2], parts[3]
	if port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return false
		}
	}
	if scheme == "http" {
		return port != "80" && (host == "localhost" || host == "127.0.0.1" || host == "[::1]")
	}
	return port != "443" && canonicalHost(host)
}

func canonicalHost(host string) bool {
	if len(host) > 253 {
		return false
	}
	if host[0] == '[' {
		ip, err := netip.ParseAddr(host[1 : len(host)-1])
		return err == nil && ip.Is6() && !ip.Is4In6() && "["+ip.String()+"]" == host
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Is4() && ip.String() == host
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if !hostLabel.MatchString(label) {
			return false
		}
	}
	return !numericEnd.MatchString(labels[len(labels)-1])
}

func (r Request) planFits() bool {
	if len(r.Fields) == 0 || len(r.Fields) > MaxFields {
		return false
	}
	if !r.destinationFits() {
		return false
	}
	seen := map[string]bool{}
	for _, f := range r.Fields {
		if !r.fieldFits(f) || seen[f.Name] {
			return false
		}
		if f.Name != "" {
			seen[f.Name] = true
		}
	}
	return true
}

func (r Request) destinationFits() bool {
	switch r.Method {
	case Fill:
		return CanonicalSite(r.Site) && r.noProgram() && (r.Submit == "" || placeID.MatchString(r.Submit))
	case Env, Stdin:
		return r.Site == "" && r.Submit == "" && !r.Keeps && (!r.Input || r.Method == Env) && CanonicalCommand(r.Argv, r.Program, r.Folder) && r.varsFit()
	default:
		return false
	}
}

func (r Request) noProgram() bool {
	return len(r.Argv) == 0 && r.Program == "" && r.Folder == "" && len(r.Vars) == 0 && !r.System && !r.Settings && !r.Input
}

// IsPasskey reports whether the person signs in themselves, so that there is
// no answer to seal.
func (r Request) IsPasskey() bool { return len(r.Fields) == 1 && r.Fields[0].Kind == Passkey }

// passkeyFits: nothing is filled, so there is no place, button or time.
func (r Request) passkeyFits() bool {
	return r.Method == Fill && r.IsPasskey() && r.Duration == Once && r.Submit == "" && r.Fields[0].Name == "" && !r.Swap && !r.Unlocked && !r.Keeps
}

func (r Request) fieldFits(f Field) bool {
	if !words(f.Label, MaxLabel) {
		return false
	}
	switch f.Kind {
	case Username, Password, Token, Other:
	case OTP:
		if len(r.Fields) != 1 || r.Duration != Once || r.Deadline-r.Asked > OTPAnswerSeconds {
			return false
		}
	case Passkey:
		return r.passkeyFits()
	default:
		return false
	}
	if r.Method == Fill {
		return f.Name == "" || (f.Name != r.Submit && placeID.MatchString(strings.TrimPrefix(f.Name, "name=")))
	}
	return namePattern.MatchString(f.Name) && (r.Method != Env || !NamesProgram(f.Name))
}

// Fill failures are fixed words. Nothing that a page wrote is ever sent.
const (
	WrongSite      = "wrong_site"
	PageChanged    = "page_changed"
	FieldMissing   = "field_missing"
	FieldAmbiguous = "field_ambiguous"
	FieldBlocked   = "field_blocked"
	FillFailed     = "fill_failed"
	// BrowserKept comes after the end of a browser that was filled in: what is
	// in its files may still be there.
	BrowserKept = "browser_kept"
)

func (s Statement) fillReportFits() bool {
	if s.Page != "" && (s.Reason != WrongSite || !CanonicalSite(s.Page)) {
		return false
	}
	if s.Submitted && s.Result != Worked {
		return false
	}
	if s.Reason == BrowserKept {
		return s.Result == Worked && s.Status == 0 || s.Result == Failed && s.Status == 1
	}
	return slices.Contains(fillReasons, s.Reason) && s.fillResultFits()
}

var fillReasons = []string{"", WrongSite, PageChanged, FieldMissing, FieldAmbiguous, FieldBlocked, FillFailed, Expired, Stopped, Lost}

func (s Statement) fillResultFits() bool {
	return (s.Result == Worked && s.Status == 0 && s.Reason == "") || (s.Result == DidNotRun && s.Status == 0) || (s.Result == Failed && s.Status == 1)
}
