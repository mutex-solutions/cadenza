package access

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Recovery codes (R55): ten, each 50 random bits written as two groups of
// five letters and digits, each working once.
const (
	recoveryCodes     = 10
	recoveryCodeBytes = 7 // 56 bits, cut to 10 base32 characters
)

var recoveryEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// newRecoveryCode returns a code like "k3vq7-m2zxa".
func newRecoveryCode() string {
	b := make([]byte, recoveryCodeBytes)
	if _, err := rand.Read(b); err != nil {
		panic("access: crypto/rand failed: " + err.Error())
	}
	s := strings.ToLower(recoveryEncoding.EncodeToString(b))[:10]
	return s[:5] + "-" + s[5:]
}

// normalizeRecoveryCode accepts a code typed with spaces, dashes or capitals.
func normalizeRecoveryCode(code string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'A' && r <= 'Z':
			return r + 'a' - 'A'
		case r >= 'a' && r <= 'z', r >= '2' && r <= '7':
			return r
		}
		return -1
	}, code)
}

// replaceCodes makes new recovery codes for an account; the old ones stop
// working. Only the hashes are stored.
func (s *Signin) replaceCodes(ctx context.Context, r Repo, account kernel.OwnerID) ([]string, error) {
	codes := make([]string, recoveryCodes)
	hashes := make([]string, recoveryCodes)
	for i := range codes {
		codes[i] = newRecoveryCode()
		hashes[i] = kernel.HashSecret(normalizeRecoveryCode(codes[i]))
	}
	return codes, r.ReplaceRecoveryCodes(ctx, account, hashes, s.d.Clock.Now())
}

// NewRecoveryCodes replaces the account's recovery codes.
func (s *Signin) NewRecoveryCodes(ctx context.Context, account kernel.OwnerID) (spec.RecoveryCodes, error) {
	var out spec.RecoveryCodes
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		codes, err := s.replaceCodes(ctx, r, account)
		if err != nil {
			return err
		}
		out.Codes = codes
		return s.log(ctx, r, account, spec.LogRecoveryNew, nil, "")
	})
	return out, err
}

// RecoverySignin signs in with a recovery code, which is then used up. It
// works even with SSO only, for the owner (ADR-0015 §2).
func (s *Signin) RecoverySignin(ctx context.Context, c Client, code string) (Grant, error) {
	n := normalizeRecoveryCode(code)
	if len(n) != 10 {
		return Grant{}, errWrongCode()
	}
	account, err := s.d.Store.UseRecoveryCode(ctx, kernel.HashSecret(n), s.d.Clock.Now())
	if kernel.Is(err, kernel.KindNotFound) {
		return Grant{}, errWrongCode()
	}
	if err != nil {
		return Grant{}, err
	}
	acct, err := s.account(ctx, account)
	if err != nil {
		return Grant{}, err
	}
	if err := s.d.Store.AppendSecurity(ctx, &SecurityEntry{ID: kernel.NewID("sl"), Account: acct.ID, At: s.d.Clock.Now(),
		Kind: spec.LogRecoveryUsed, Method: spec.MethodRecovery, Device: accessdomain.DeviceName(c.UserAgent), Where: c.IP}); err != nil {
		return Grant{}, err
	}
	g, err := s.open(ctx, c, acct, spec.MethodRecovery)
	g.NeedsPasskey = true
	return g, err
}

func errWrongCode() error {
	return kernel.Unauthorized("that code doesn't work").WithFix("check the code; each recovery code works once")
}
