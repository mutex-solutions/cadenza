package account

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type usageRepo struct {
	Repo
	used Usage
}

func (r usageRepo) Usage(context.Context, kernel.OwnerID) (Usage, error) { return r.used, nil }

func TestQuotaRefusalUsesReadableAmounts(t *testing.T) {
	s := &Service{d: Deps{Config: Config{DefaultQuota: Quota{MaxArtifacts: 10000, MaxBytes: 2 << 30}}}}
	for _, tc := range []struct {
		used Usage
		want string
	}{
		{Usage{Bytes: 2 << 30}, "2 of 2 GB used"},
		{Usage{Bytes: 179720}, "176 KB of 2 GB used"},
		{Usage{Bytes: 1 << 28}, "0.3 of 2 GB used"},
		{Usage{Bytes: 2<<30 + 1}, "1 byte over 2 GB"},
		{Usage{Bytes: 2<<30 - 1}, "1 byte left of 2 GB"},
		{Usage{Artifacts: 9999}, "9,999 of 10,000 used"},
	} {
		add := Usage{Bytes: 2 << 30, Artifacts: 2}
		err := s.allowUsage(t.Context(), usageRepo{used: tc.used}, "member", add)
		if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "delete artifacts") {
			t.Errorf("want %q with advice, got %v", tc.want, err)
		}
	}
}

func TestOneByteLimit(t *testing.T) {
	s := &Service{d: Deps{Config: Config{DefaultQuota: Quota{MaxBytes: 1}}}}
	err := s.allowUsage(t.Context(), usageRepo{used: Usage{Bytes: 1}}, "member", Usage{Bytes: 1})
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "1 of 1 byte used") {
		t.Errorf("one byte: %v", err)
	}
}
