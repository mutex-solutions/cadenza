package account

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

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
		err := s.allowBeside("member", tc.used, add)
		if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "delete artifacts") {
			t.Errorf("want %q with advice, got %v", tc.want, err)
		}
	}
}

func TestOneByteLimit(t *testing.T) {
	s := &Service{d: Deps{Config: Config{DefaultQuota: Quota{MaxBytes: 1}}}}
	err := s.allowBeside("member", Usage{Bytes: 1}, Usage{Bytes: 1})
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "1 of 1 byte used") {
		t.Errorf("one byte: %v", err)
	}
}

// Once the files nothing uses fill a limit of their own, no new file goes in,
// though the storage limit has room. What brings no file still does.
func TestARefusalForFilesNothingUsesSaysSo(t *testing.T) {
	s := &Service{d: Deps{Config: Config{DefaultQuota: Quota{MaxBytes: 1000}}}}
	full := Usage{Bytes: 100, KeptBytes: 1000}
	err := s.allowBeside("member", full, Usage{Bytes: 1})
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "files that aren't in use have reached their own limit: ") {
		t.Errorf("a new file: %v", err)
	}
	for name, add := range map[string]Usage{"a template": {Bytes: 10, Definitions: 10}, "nothing": {}} {
		if err := s.allowBeside("member", full, add); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := s.allowBeside("member", Usage{Bytes: 100, KeptBytes: 999}, Usage{Bytes: 900}); err != nil {
		t.Errorf("a byte under: %v", err)
	}
}

// Files have the room beside the templates and blocks, so the refusal of one
// names what the usage page shows: what is stored without them.
func TestARefusedFileNamesWhatFilesUse(t *testing.T) {
	s := &Service{d: Deps{Config: Config{DefaultQuota: Quota{MaxBytes: 150_000}}}}
	used := Usage{Bytes: 217_390, Definitions: 97_390}
	if err := s.allowBeside("member", used, Usage{Bytes: 30_000}); err != nil {
		t.Errorf("a file that takes all the room left: %v", err)
	}
	err := s.allowBeside("member", used, Usage{Bytes: 30_001})
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), ": 117 of 146 KB used") {
		t.Errorf("a file of a byte more: %v", err)
	}
}
