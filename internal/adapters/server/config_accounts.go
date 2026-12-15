package server

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// AccountsConfig is how accounts run (ADR-0011): the mode, email and limits.
type AccountsConfig struct {
	Mode          string // CADENZA_MODE: "local" or "public" locks the mode; empty leaves it to Settings
	SMTPURL       string // CADENZA_SMTP_URL, e.g. smtps://user:password@smtp.example.com:465
	SMTPFrom      string // CADENZA_SMTP_FROM, e.g. "Cadenza <cadenza@example.com>"
	QuotaItems    int64  // CADENZA_QUOTA_ARTIFACTS: artifacts per account; 0 for no limit
	QuotaMB       int64  // CADENZA_QUOTA_MB: stored megabytes per account; 0 for no limit
	InvitesPerDay int    // CADENZA_INVITES_PER_DAY: invites each person may send a day
}

// loadAccounts reads the accounts settings through get.
func loadAccounts(get func(k, def string) string) (AccountsConfig, error) {
	c := AccountsConfig{Mode: strings.ToLower(strings.TrimSpace(get("CADENZA_MODE", ""))), SMTPURL: get("CADENZA_SMTP_URL", ""), SMTPFrom: get("CADENZA_SMTP_FROM", "")}
	if c.Mode != "" && !account.ValidMode(c.Mode) {
		return c, fmt.Errorf("CADENZA_MODE must be local or public")
	}
	if c.SMTPURL != "" && c.SMTPFrom == "" {
		return c, fmt.Errorf("CADENZA_SMTP_URL is set, so CADENZA_SMTP_FROM is required (for example: Cadenza <cadenza@example.com>)")
	}
	var err error
	if c.QuotaItems, err = nonNegative(get, "CADENZA_QUOTA_ARTIFACTS"); err != nil {
		return c, err
	}
	if c.QuotaMB, err = nonNegative(get, "CADENZA_QUOTA_MB"); err != nil {
		return c, err
	}
	n, err := nonNegative(get, "CADENZA_INVITES_PER_DAY")
	c.InvitesPerDay = int(n)
	return c, err
}

func nonNegative(get func(k, def string) string, key string) (int64, error) {
	v := get(key, "0")
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a whole number, 0 or more", key)
	}
	return n, nil
}

// accountConfig is the account context's view of the settings.
func (c Config) accountConfig() account.Config {
	return account.Config{ModeEnv: c.Accounts.Mode, PublicURL: c.PublicURL, InvitesPerDay: c.Accounts.InvitesPerDay,
		DefaultQuota: account.Quota{MaxArtifacts: c.Accounts.QuotaItems, MaxBytes: c.Accounts.QuotaMB << 20}}
}
