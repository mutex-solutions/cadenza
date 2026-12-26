package access

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Ten single-use codes, each 128 bits in unpadded base32.
const (
	recoveryCodes     = 10
	recoveryCodeBytes = 16
	recoveryDigits    = 26
)

var recoveryEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// Group the digits so a person can copy a few at a time.
func newRecoveryCode() string {
	b := make([]byte, recoveryCodeBytes)
	if _, err := rand.Read(b); err != nil {
		panic("access: crypto/rand failed: " + err.Error())
	}
	s := strings.ToLower(recoveryEncoding.EncodeToString(b))
	return strings.Join([]string{s[:5], s[5:10], s[10:15], s[15:20], s[20:]}, "-")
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
		hashes[i] = recoveryHash(normalizeRecoveryCode(codes[i]))
	}
	return codes, r.ReplaceRecoveryCodes(ctx, account, hashes, s.d.Clock.Now())
}

// NewRecoveryCodes replaces the account's recovery codes.
func (s *Signin) NewRecoveryCodes(ctx context.Context, account kernel.OwnerID) (RecoveryCodes, error) {
	var out RecoveryCodes
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		codes, err := s.replaceCodes(ctx, r, account)
		if err != nil {
			return err
		}
		out.Codes = codes
		return s.log(ctx, r, account, LogRecoveryNew, nil, "")
	})
	return out, err
}

// RecoverySignin signs in with a recovery code, which is then used up. It
// works even with SSO only, for the owner.
func (s *Signin) RecoverySignin(ctx context.Context, c Client, code string) (Grant, error) {
	n := normalizeRecoveryCode(code)
	if len(n) != 10 && len(n) != recoveryDigits {
		return Grant{}, errWrongCode()
	}
	g, err := s.openWith(ctx, c, MethodRecovery, func(r Repo) (*Account, error) {
		account, err := r.UseRecoveryCode(ctx, recoveryHash(n), s.d.Clock.Now())
		if err != nil {
			return nil, err
		}
		acct, err := r.Account(ctx, account)
		if err != nil {
			return nil, err
		}
		if err := s.allowed(ctx, r, acct, MethodRecovery); err != nil {
			return nil, err
		}
		return acct, r.AppendSecurity(ctx, &SecurityEntry{ID: kernel.NewID("sl"), Account: acct.ID, At: s.d.Clock.Now(),
			Kind: LogRecoveryUsed, Method: MethodRecovery, Device: accessdomain.DeviceName(c.UserAgent), Where: c.IP})
	})
	if kernel.Is(err, kernel.KindNotFound) || kernel.Is(err, kernel.KindForbidden) {
		return Grant{}, errWrongCode()
	}
	return g, err
}

func errWrongCode() error {
	return kernel.Unauthorized("that code doesn't work").WithFix("check the code; each recovery code works once")
}

// The version lets Settings distinguish unused short codes without storing their text.
func recoveryHash(n string) string {
	hash := kernel.HashSecret(n)
	if len(n) == recoveryDigits {
		return "v2:" + hash
	}
	return hash
}
