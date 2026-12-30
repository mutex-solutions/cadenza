package legal

import (
	"net/mail"
	"net/url"
	"path"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// field is one value from a form, with the most characters it may have.
type field struct {
	name  string
	value string
	limit int
}

// reserved are the addresses a report can never take down: the API, the
// agents' connection, operations, the report form itself and the files
// served from disk (taken down through the page that shows them).
var reserved = []string{"/api", "/mcp", "/healthz", "/metrics", "/report", "/blobs", "/config.js", "/assets"}

func reportFields(in ReportInput) []field {
	return []field{{"url", in.URL, maxURL}, {"name", in.Name, maxShort}, {"email", in.Email, maxShort},
		{"details", in.Details, maxDetails}, {"signature", in.Signature, maxShort}}
}

func counterFields(in CounterInput) []field {
	return []field{{"name", in.Name, maxShort}, {"email", in.Email, maxShort}, {"address", in.Address, maxAddress},
		{"details", in.Details, maxDetails}, {"signature", in.Signature, maxShort}}
}

// checkFields refuses text that is too long or can't be stored.
func checkFields(fs []field) error {
	for _, f := range fs {
		if err := kernel.CheckChars(f.name, f.value, f.limit); err != nil {
			return err
		}
	}
	return nil
}

// plainLine is what somebody sees of a sender's name, address or signature, on
// one line: "" when that is nothing.
func plainLine(v string) string { return kernel.CleanName(kernel.SeenSigns(v)) }

// requireAll refuses the first empty field.
func requireAll(fs []field) error {
	for _, f := range fs {
		if strings.TrimSpace(f.value) == "" {
			return kernel.Invalid("%s is required", f.name).WithFix("fill in %s", f.name)
		}
	}
	return nil
}

func checkEmail(v string) error {
	if err := kernel.CheckMailAddress(v); err != nil {
		return err
	}
	a, err := mail.ParseAddress(v)
	if err != nil || a.Address != strings.TrimSpace(v) || strings.ContainsAny(v, "?&%") {
		return kernel.Invalid("%q is not an email address", v).WithFix("enter an address like you@example.com")
	}
	return nil
}

// TargetPath turns a reported URL into the cleaned path it names on this
// server: the URL must be http(s) on one of hosts, and not the server's own
// machinery (reserved) or its front page.
func TargetPath(raw string, hosts []string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", kernel.Invalid("%q is not a web address", raw).WithFix("paste the full address, starting with https://")
	}
	if !hostIn(u.Hostname(), hosts) {
		return "", kernel.Invalid("%s is not on this server", u.Hostname()).
			WithFix("report content to the server it is on; this one answers on %s", strings.Join(hosts, ", "))
	}
	p := path.Clean("/" + u.Path)
	if p == "/" || isReserved(p) {
		return "", kernel.Invalid("%s is not content that can be reported", p).
			WithFix("paste the address of the page or file itself")
	}
	return p, nil
}

func hostIn(h string, hosts []string) bool {
	for _, x := range hosts {
		if strings.EqualFold(h, x) {
			return true
		}
	}
	return false
}

func isReserved(p string) bool {
	for _, r := range reserved {
		if p == r || strings.HasPrefix(p, r+"/") {
			return true
		}
	}
	return false
}
