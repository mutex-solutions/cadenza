package artifactlang

import (
	"strings"
	"testing"
)

func TestOptionalLanguage(t *testing.T) {
	for _, tag := range []string{"", "vi", "en-GB", "zh-Hant-TW", "es-419", "und", "x-private", "x-a-a", "en-x-1901-1901", "en-a-foo-b-foo", "de-1901-x-1901",
		"x" + strings.Repeat("-a", 127)} { // 255 bytes, the most
		if err := Check(tag); err != nil {
			t.Errorf("%q: %v", tag, err)
		}
	}
	for _, tag := range []string{"vi_VN", "vi-", "-vi", "en--GB", "vi en", "123", "bad!tag",
		"de-1901-1901", "sl-rozaj-rozaj", "sl-rozaj-ROZAJ", "en-a-foo-a-bar", "en-a-foo-A-bar", "en-u-ca-gregory-u-nu-latn", "x" + strings.Repeat("-abcd", 60)} {
		if Check(tag) == nil {
			t.Errorf("accepted %q", tag)
		}
	}
}
