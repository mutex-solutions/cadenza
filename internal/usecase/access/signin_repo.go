package access

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// SigninRepo is the storage signing in needs. Get* methods return a kernel
// NotFound error when nothing matches. Devices, like machines, change one
// column at a time and only while not ended, so nothing undoes a sign-out.
type SigninRepo interface {
	Accounts
	account.JoinRepo
	account.InviteRepo
	AcceptTerms(ctx context.Context, subject, version string, at time.Time) error
	// SetPendingAccountEmail stores the address waiting for verification;
	// the verified email stays active until it is verified. An empty address
	// clears any pending one.
	SetPendingAccountEmail(ctx context.Context, id kernel.OwnerID, email string) error
	// VerifyAccountEmail makes the pending address its account's verified
	// email and clears pending; false if that address was not pending.
	// Conflict if another account has verified it.
	VerifyAccountEmail(ctx context.Context, id kernel.OwnerID, email string) (bool, error)

	// Whatever ends a sign-in, here or of a Local device, also closes the keys
	// given through it and through the apps handed from it, and cancels what
	// they approved and no device has collected. Everything that ends a sign-in,
	// gives a key, approves a device or collects an approval locks in one order:
	// the account (LockOwner), its computers by id, then keys and approvals.

	CreateSigninDevice(ctx context.Context, d *accessdomain.Device) error
	GetSigninDevice(ctx context.Context, id string) (*accessdomain.Device, error)
	GetSigninDeviceByToken(ctx context.Context, tokenHash string) (*accessdomain.Device, error)
	TouchSigninDevice(ctx context.Context, id string, at time.Time) error
	// RenewSigninDevice gives a live device a new token; false if it was signed out.
	RenewSigninDevice(ctx context.Context, r DeviceRenewal) (bool, error)
	// EndSigninDevice signs a device out; false if it already was.
	EndSigninDevice(ctx context.Context, account kernel.OwnerID, id string, at time.Time) (bool, error)
	// ClearSigninDeviceParent detaches a device from the sign-in it was
	// handed from, so signing that sign-in out no longer ends this one.
	ClearSigninDeviceParent(ctx context.Context, account kernel.OwnerID, id string) error
	// EndOtherSigninDevices signs out every device of the account but keep.
	EndOtherSigninDevices(ctx context.Context, account kernel.OwnerID, keep string, at time.Time) (int, error)
	// ListSigninDevices lists the account's devices that are signed in at now.
	ListSigninDevices(ctx context.Context, account kernel.OwnerID, now time.Time) ([]accessdomain.Device, error)

	CreateRefreshToken(ctx context.Context, t *RefreshToken) error
	GetRefreshToken(ctx context.Context, tokenHash string) (*RefreshToken, error)
	// UseRefreshToken marks a token used; false if it was used before.
	UseRefreshToken(ctx context.Context, tokenHash string, at time.Time) (bool, error)

	CreatePasskey(ctx context.Context, p *Passkey) error
	GetPasskey(ctx context.Context, id []byte) (*Passkey, error)
	ListPasskeys(ctx context.Context, account kernel.OwnerID) ([]Passkey, error)
	// UsePasskey stores a passkey's new counter and backup state after a sign-in.
	UsePasskey(ctx context.Context, p *Passkey) error
	// DeletePasskey removes one; false if the account has no such passkey.
	DeletePasskey(ctx context.Context, account kernel.OwnerID, id []byte) (bool, error)

	// PasskeySettings is what an account's sign-in settings show, in one read.
	PasskeySettings(ctx context.Context, account kernel.OwnerID) (PasskeySettings, error)
	// ReplaceRecoveryCodes drops the account's codes and stores these hashes.
	ReplaceRecoveryCodes(ctx context.Context, account kernel.OwnerID, hashes []string, at time.Time) error
	// UseRecoveryCode marks an unused code used and returns its account;
	// NotFound if no unused code has this hash.
	UseRecoveryCode(ctx context.Context, hash string, at time.Time) (kernel.OwnerID, error)

	EmailCodeRepo

	CreateStep(ctx context.Context, s *Step) error
	// TakeStep removes and returns a step, so each is used at most once.
	TakeStep(ctx context.Context, kind, idHash string) (*Step, error)
	// DeleteSteps removes every step of a kind.
	DeleteSteps(ctx context.Context, kind string) error
	DeleteExpiredSteps(ctx context.Context, now time.Time) (int, error)

	// SSOAccount is the account linked to a provider's user; NotFound if none.
	SSOAccount(ctx context.Context, issuer, subject string) (kernel.OwnerID, error)
	// SSOIssuers are the providers account has a company account of connected.
	SSOIssuers(ctx context.Context, account kernel.OwnerID) ([]string, error)
	LinkSSO(ctx context.Context, issuer, subject string, account kernel.OwnerID, at time.Time) error

	AppendSecurity(ctx context.Context, e *SecurityEntry) error
	SecurityLog(ctx context.Context, account kernel.OwnerID, limit int) ([]SecurityEntry, error)

	// SigninSettings returns the stored settings JSON; NotFound if never saved.
	SigninSettings(ctx context.Context) ([]byte, error)
	SaveSigninSettings(ctx context.Context, data []byte, at time.Time) error
}

// DeviceRenewal is a new token for a device: an app's renewal.
type DeviceRenewal struct {
	ID             string
	TokenHash      string
	TokenExpiresAt time.Time
	ExpiresAt      time.Time
	At             time.Time
}

// RefreshToken is one of an app's refresh tokens; each works once.
type RefreshToken struct {
	TokenHash string
	DeviceID  string
	Account   kernel.OwnerID
	CreatedAt time.Time
	ExpiresAt time.Time
	UsedAt    *time.Time
}

// Step kinds: the short-lived parts of a sign-in.
const (
	StepPasskeyLogin  = "passkey-login"
	StepPasskeyAdd    = "passkey-add"
	StepEmailVerify   = "email-verify"
	StepSSO           = "sso"
	StepAppCode       = "app-code"
	StepSecondFactor  = "second-factor"
	stepLifetimeShort = 5 * time.Minute
	// EmailLinkTTL is how long an emailed link works.
	EmailLinkTTL = 10 * time.Minute
	appCodeTTL   = time.Minute
)

// Step is one short-lived part of a sign-in, named by the hash of a secret
// the browser or app holds. BindingHash, when set, is the browser that
// started it: only that browser can finish it.
type Step struct {
	IDHash      string
	Kind        string
	Account     kernel.OwnerID
	BindingHash string
	Data        []byte
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

// SecurityEntry is one line of an account's security log.
type SecurityEntry struct {
	ID      string
	Account kernel.OwnerID
	At      time.Time
	Kind    string
	Method  string
	Device  string
	Where   string
	Detail  string
}

// PasskeySettings are an account's passkeys, whether legacy recovery codes are
// unused, and the server's stored sign-in settings (nil if never saved).
type PasskeySettings struct {
	Passkeys []Passkey
	OldCodes bool
	Server   []byte
}
