package sharingdomain

import (
	"testing"
	"time"
)

func TestShapeHandle(t *testing.T) {
	for in, want := range map[string]string{
		"mai.tran": "mai.tran", "tran thi mai": "tran.thi.mai", "mai_tran--x": "mai.tran.x", "..mai..": "mai", "m4i": "m4i",
		"0912345678": "", "09.12": "", "m": "", "": "", "ひろ": "",
		"abcdefghij.abcdefghij.abcdefghij.abcdefg": "abcdefghij.abcdefghij.abcdef", // 40 characters, cut to 28
		"abcdefghij.abcdefghij.abcde.fg":           "abcdefghij.abcdefghij.abcde",  // no dot at the end
	} {
		if got := ShapeHandle(in); got != want || got != "" && CheckHandle(got) != nil {
			t.Errorf("%q gives %q, want %q", in, got, want)
		}
	}
}

func TestSeeds(t *testing.T) {
	first := func(company, email string, names ...string) Seed {
		for _, s := range Seeds(company, email, names...) {
			if h := ShapeHandle(s.Text); h != "" && !NewReserved(nil).Has(h) {
				return Seed{h, s.From}
			}
		}
		return Seed{}
	}
	for _, c := range []struct {
		company, email string
		names          []string
		want           Seed
	}{
		{"", "mai.tran@gmail.com", nil, Seed{"mai.tran", KeptFromEmail}},
		{"", "Mai+work@x.vn", nil, Seed{"mai", KeptFromEmail}},
		{`ACME\long`, "l.dinh@acme.dev", nil, Seed{"long", KeptFromCompany}},
		{"long@acme.dev", "l.dinh@acme.dev", nil, Seed{"long", KeptFromCompany}},
		{"", "info@lumen.vn", []string{"", "mai"}, Seed{"mai", KeptFromName}},
		{"", "info@lumen.vn", nil, Seed{"lumen", KeptFromEmail}},
		{"", "support@mail.lumen.com.vn", nil, Seed{"lumen", KeptFromEmail}},
		{"", "info@gmail.com", nil, Seed{}},
		{"", "info@yahoo.com.vn", nil, Seed{}},
		{"", "0912345678@gmail.com", nil, Seed{}},
		{"", "", nil, Seed{}},
	} {
		if got := first(c.company, c.email, c.names...); got != c.want {
			t.Errorf("%q %q %q: %+v, want %+v", c.company, c.email, c.names, got, c.want)
		}
	}
}

// Our words and the operator's can't be chosen, nor what looks like them; an
// ordinary name that only shares letters with one can.
func TestReserved(t *testing.T) {
	r := NewReserved([]string{" HR", "@acme", ""})
	for _, h := range []string{"admin", "adm1n", "a.d.min", "all", "a11", "cadenza", "cadenza-help", "cad3nza.x", "mutex.team", "hr", "h-r", "acme"} {
		if !r.Has(h) {
			t.Errorf("%s is free", h)
		}
	}
	for _, h := range []string{"ali", "mai", "adminton", "acme.long", "hr.mai", "hellen", "steam"} {
		if r.Has(h) {
			t.Errorf("%s is reserved", h)
		}
	}
	if NewReserved(nil).Has("hr") {
		t.Error("hr is reserved without the operator's word")
	}
	if !NewReserved([]string{"@Ali"}).Has("ali") || NewReserved([]string{"all"}).Has("ali") {
		t.Error("ali is free only until the operator reserves that very word")
	}
}

func TestWithoutDigits(t *testing.T) {
	for h, want := range map[string]string{"mai.tran.62": "mai.tran", "mai.47": "mai", "mai47": "mai47", "mai.tran": "mai.tran", "mai.4b": "mai.4b", ".47": ".47"} {
		if got := WithoutDigits(h); got != want {
			t.Errorf("%s: %s, want %s", h, got, want)
		}
	}
}

func TestHandleTimes(t *testing.T) {
	now := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	p := DefaultProfile("o")
	p.GoLive("mai", now)
	if !p.ChangeHandleAt(now).IsZero() {
		t.Fatal("the first choice counts as a change")
	}
	p.GoLive("mai.tran", now)
	if at := p.ChangeHandleAt(now.Add(HandleChangeEvery - 1)); !at.Equal(now.Add(HandleChangeEvery)) {
		t.Fatalf("again at %v", at)
	}
	if !p.ChangeHandleAt(now.Add(HandleChangeEvery)).IsZero() {
		t.Fatal("no change after 30 days")
	}
	changed, taken := NewOldHandle("o", "mai", HandleChanged, now), NewOldHandle("o", "mai", HandleTaken, now)
	if !changed.Held(now.Add(HandleHeldFor-1)) || changed.Held(now.Add(HandleHeldFor)) {
		t.Fatal("a changed handle is held for 90 days")
	}
	if !taken.Held(now.Add(100 * HandleHeldFor)) {
		t.Fatal("a handle taken away is free again")
	}
}
