package legal

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// OwnerSubject names the server's owner (the first account) in terms
// acceptance; accounts added in v0.2.2 use their own ids.
const OwnerSubject = "owner"

// TermsVersion is the version of the terms people must accept; empty when
// the server has none.
func (s *Service) TermsVersion() string { return s.d.TermsVersion }

// CheckTerms refuses to make an account unless the person accepted the
// current terms. A server without terms accepts anything.
func (s *Service) CheckTerms(accepted string) error {
	if s.d.TermsVersion == "" || accepted == s.d.TermsVersion {
		return nil
	}
	if accepted == "" {
		return kernel.Invalid("accept the terms of service to continue").
			WithFix("read the terms (version %s) and tick the box to accept them", s.d.TermsVersion)
	}
	return kernel.Invalid("the terms changed: you accepted version %s, the current one is %s", accepted, s.d.TermsVersion).
		WithFix("reload the page, read the current terms and accept them")
}

// RecordTerms stores that subject accepted the current terms (after
// CheckTerms passed and the account was made). Nothing is stored when the
// server has no terms.
func (s *Service) RecordTerms(ctx context.Context, subject string) error {
	if s.d.TermsVersion == "" {
		return nil
	}
	return s.d.Store.AcceptTerms(ctx, subject, s.d.TermsVersion, s.d.Clock.Now())
}

// AcceptedTerms is the latest terms version subject accepted, and when; ""
// if none.
func (s *Service) AcceptedTerms(ctx context.Context, subject string) (string, time.Time, error) {
	return s.d.Store.AcceptedTerms(ctx, subject)
}
