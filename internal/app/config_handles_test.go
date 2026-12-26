package app

import (
	"slices"
	"strings"
	"testing"
)

// The people field offers everybody on a server whose people were invited,
// and only people you know where strangers can sign up; the setting wins.
func TestConfigPeopleField(t *testing.T) {
	for _, c := range []struct {
		signup, field string
		everybody     bool
	}{{"", "", true}, {"invite", "", true}, {"open", "", false}, {"open", "Everybody", true}, {"", " known ", false}} {
		got, err := LoadConfig(env(smtpEnv(t, map[string]string{"CADENZA_SIGNUP": c.signup, "CADENZA_PEOPLE_FIELD": c.field})))
		if err != nil || got.Accounts.OffersEverybody != c.everybody {
			t.Errorf("sign-up %q, field %q: everybody %v, %v", c.signup, c.field, got.Accounts.OffersEverybody, err)
		}
	}
	if _, err := LoadConfig(env(smtpEnv(t, map[string]string{"CADENZA_PEOPLE_FIELD": "contacts"}))); err == nil || !strings.Contains(err.Error(), "CADENZA_PEOPLE_FIELD must be everybody or known") {
		t.Errorf("a wrong value: %v", err)
	}
}

func TestConfigReservedNames(t *testing.T) {
	got, err := LoadConfig(env(smtpEnv(t, map[string]string{"CADENZA_RESERVED_NAMES": "HR, acme ,,legal"})))
	if err != nil || !slices.Equal(got.Accounts.ReservedNames, []string{"hr", "acme", "legal"}) {
		t.Fatalf("%q, %v", got.Accounts.ReservedNames, err)
	}
}
