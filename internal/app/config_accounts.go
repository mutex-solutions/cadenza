package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// AccountsConfig is how accounts run: the mode, email and limits.
type AccountsConfig struct {
	FairUseOff    bool   // CADENZA_FAIR_USE=off on a trusted internal server
	Mode          string // CADENZA_MODE: "local" or "public" locks the mode; empty leaves it to Settings
	SMTPURL       string // CADENZA_SMTP_URL, e.g. smtps://user:password@smtp.example.com:465
	SMTPFrom      string // CADENZA_SMTP_FROM, e.g. "Cadenza <cadenza@example.com>"
	QuotaItems    int64  // CADENZA_QUOTA_ARTIFACTS: artifacts per account; 0 for no limit
	QuotaMB       int64  // CADENZA_QUOTA_MB: stored megabytes per account; 0 for no limit
	InvitesPerDay int    // CADENZA_INVITES_PER_DAY: invites each person may send a day
	ImportMaxMB   int64  // CADENZA_IMPORT_MAX_MB: the largest import upload; 0 for the built-in 4 GB
	// OpenSignup is CADENZA_SIGNUP=open: in Public mode any address that
	// proves itself with an emailed code gets an account. The default,
	// invite, keeps accounts to invites.
	OpenSignup bool
	// OwnerEmail is CADENZA_OWNER_EMAIL, normalized: first-run setup makes
	// only this address the owner, after an emailed link proves it.
	OwnerEmail string
	// ReservedNames are CADENZA_RESERVED_NAMES: @names nobody can choose, on
	// top of ours.
	ReservedNames []string
	// OffersEverybody is CADENZA_PEOPLE_FIELD=everybody: the people field
	// offers everyone on the server, not only people its owner knows. The
	// default follows OpenSignup, as strangers can join there.
	OffersEverybody bool
	// TurnstileSiteKey and TurnstileSecret (CADENZA_TURNSTILE_SITE_KEY,
	// CADENZA_TURNSTILE_SECRET) turn on Cloudflare Turnstile for the web
	// app's public forms; both or neither.
	TurnstileSiteKey string
	TurnstileSecret  string
}

// loadAccounts reads the accounts settings through get.
func loadAccounts(get func(string) string) (AccountsConfig, error) {
	c := AccountsConfig{Mode: strings.ToLower(strings.TrimSpace(get("CADENZA_MODE"))), SMTPURL: get("CADENZA_SMTP_URL"), SMTPFrom: get("CADENZA_SMTP_FROM")}
	if c.Mode != "" && !account.ValidMode(c.Mode) {
		return c, fmt.Errorf("CADENZA_MODE must be local or public")
	}
	if c.SMTPURL != "" && c.SMTPFrom == "" {
		return c, fmt.Errorf("CADENZA_SMTP_URL is set, so CADENZA_SMTP_FROM is required (for example: Cadenza <cadenza@example.com>)")
	}
	c.TurnstileSiteKey, c.TurnstileSecret = strings.TrimSpace(get("CADENZA_TURNSTILE_SITE_KEY")), strings.TrimSpace(get("CADENZA_TURNSTILE_SECRET"))
	if (c.TurnstileSiteKey == "") != (c.TurnstileSecret == "") {
		return c, fmt.Errorf("set both CADENZA_TURNSTILE_SITE_KEY and CADENZA_TURNSTILE_SECRET, or neither")
	}
	var err error
	if c.FairUseOff, err = fairUseOff(get("CADENZA_FAIR_USE")); err != nil {
		return c, err
	}
	if c.OpenSignup, err = signupMode(get("CADENZA_SIGNUP"), c.SMTPURL); err != nil {
		return c, err
	}
	if c.OffersEverybody, err = peopleField(get("CADENZA_PEOPLE_FIELD"), c.OpenSignup); err != nil {
		return c, err
	}
	c.ReservedNames = lowerList(splitList(get("CADENZA_RESERVED_NAMES")))
	if c.OwnerEmail, err = ownerEmail(get("CADENZA_OWNER_EMAIL"), c.SMTPURL); err != nil {
		return c, err
	}
	if c.QuotaItems, err = nonNegative(get, "CADENZA_QUOTA_ARTIFACTS"); err != nil {
		return c, err
	}
	if c.QuotaMB, err = nonNegative(get, "CADENZA_QUOTA_MB"); err != nil {
		return c, err
	}
	if c.ImportMaxMB, err = nonNegative(get, "CADENZA_IMPORT_MAX_MB"); err != nil {
		return c, err
	}
	n, err := nonNegative(get, "CADENZA_INVITES_PER_DAY")
	c.InvitesPerDay = int(n)
	return c, err
}

func fairUseOff(v string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "on":
		return false, nil
	case "off":
		return true, nil
	default:
		return false, fmt.Errorf("CADENZA_FAIR_USE must be on or off")
	}
}

// ownerEmail reads CADENZA_OWNER_EMAIL: setup by email needs email to send.
func ownerEmail(v, smtpURL string) (string, error) {
	if v == "" {
		return "", nil
	}
	addr, err := access.NormalizeEmail(v)
	if err != nil {
		return "", fmt.Errorf("CADENZA_OWNER_EMAIL must be one email address such as owner@example.com")
	}
	if smtpURL == "" {
		return "", fmt.Errorf("CADENZA_OWNER_EMAIL is set, so CADENZA_SMTP_URL and CADENZA_SMTP_FROM are required: " +
			"the owner proves the address with an emailed link")
	}
	return addr, nil
}

// signupMode reads CADENZA_SIGNUP: open sign-up proves addresses by email,
// so it needs email to send.
func signupMode(v, smtpURL string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", access.SignupInvite:
		return false, nil
	case access.SignupOpen:
		if smtpURL == "" {
			return false, fmt.Errorf("CADENZA_SIGNUP is open, so CADENZA_SMTP_URL and CADENZA_SMTP_FROM are required: " +
				"new accounts prove their address with an emailed code")
		}
		return true, nil
	}
	return false, fmt.Errorf("CADENZA_SIGNUP must be invite or open")
}

// peopleField reads CADENZA_PEOPLE_FIELD: whether it offers everybody.
func peopleField(v string, openSignup bool) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "":
		return !openSignup, nil
	case sharing.OffersEverybody:
		return true, nil
	case sharing.OffersKnown:
		return false, nil
	}
	return false, fmt.Errorf("CADENZA_PEOPLE_FIELD must be everybody or known")
}

func nonNegative(get func(string) string, key string) (int64, error) {
	v := get(key)
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a whole number, 0 or more", key)
	}
	return n, nil
}
