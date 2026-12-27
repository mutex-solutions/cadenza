package keywire_test

import (
	"crypto/ed25519"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// The apps are written against limits.json alone: a rule without a case there
// can be missing on their side and nobody hears of it.
func TestSharedLimitsHaveACaseForEveryRule(t *testing.T) {
	v := load(t)
	var edges struct {
		Cases []struct{ Case, Old, New, Want string } `json:"cases"`
	}
	readJSON(t, "limits.json", &edges)
	odd := func(s string) bool {
		return strings.ContainsFunc(s, func(c rune) bool { return c < 0x20 || c > 0x7e })
	}
	sizes := map[string]bool{}
	refused := map[string]bool{}
	for _, c := range edges.Cases {
		body := strings.Replace(v.Request, c.Old, c.New, 1)
		sizes[fmt.Sprint(len(body), " bytes ", c.Want)] = true
		if name, _, ok := strings.Cut(strings.TrimPrefix(c.New, `"`), `"`); ok && c.Want == "malformed" && odd(c.New) {
			refused[name] = true
		}
	}
	for _, name := range []string{"id", "server", "account", "machine", "profile", "address", "methods", "name", "says_agent"} {
		if !refused[name] {
			t.Errorf("no case has a refused letter in %s", name)
		}
	}
	for _, size := range []string{"4096 bytes ok", "4097 bytes malformed"} {
		if !sizes[size] {
			t.Errorf("no case has %s", size)
		}
	}
}

// Each string of a message keeps to its letters by itself, written and read.
func TestEveryStringKeepsToItsLetters(t *testing.T) {
	v := load(t)
	r, err := keywire.ParseRequest([]byte(v.Request))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"é", "\x1f", "\x7f"} {
		for name, change := range map[string]func(*keywire.Request){
			"id": func(r *keywire.Request) { r.ID += bad }, "server": func(r *keywire.Request) { r.Server += bad },
			"account": func(r *keywire.Request) { r.Account += bad }, "machine": func(r *keywire.Request) { r.Machine += bad },
			"profile": func(r *keywire.Request) { r.Profile += bad }, "address": func(r *keywire.Request) { r.Address += bad },
			"methods": func(r *keywire.Request) { r.Methods = []string{"GET", bad} },
		} {
			changed := r
			change(&changed)
			if _, err := keywire.EncodeRequest(changed); said(err) != "malformed" {
				t.Errorf("%q in %s: %s", bad, name, said(err))
			}
		}
	}
	long := r
	long.SaysTask = strings.Repeat("a", 201)
	if _, err := keywire.EncodeRequest(long); said(err) != "malformed" {
		t.Errorf("201 bytes of the task: %s", said(err))
	}
	for _, c := range []struct{ name, old, new string }{
		{"a letter in the id", `"id":"kr_`, `"id":"é`}, {"a time below zero", `"at":1798387260`, `"at":-1`}, {"a status below zero", `"status":200`, `"status":-200`},
	} {
		body := strings.Replace(v.Statement, c.old, c.new, 1)
		if _, err := keywire.ParseStatement([]byte(body)); body == v.Statement || said(err) != "malformed" {
			t.Errorf("statement, %s: %s", c.name, said(err))
		}
	}
	s, err := keywire.ParseStatement([]byte(v.Statement))
	if err != nil {
		t.Fatal(err)
	}
	s.Op, s.Reason = keywire.OpEnd, "because"
	if _, err := keywire.ParseStatement(keywire.EncodeStatement(s)); said(err) != "malformed" {
		t.Errorf("a reason nobody knows: %s", said(err))
	}
	p, err := keywire.ParsePair([]byte(v.Pair))
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*keywire.Pair){
		"server": func(p *keywire.Pair) { p.Server += "é" }, "account": func(p *keywire.Pair) { p.Account += "é" },
		"machine": func(p *keywire.Pair) { p.Machine += "é" }, "os": func(p *keywire.Pair) { p.OS += "é" }, "at": func(p *keywire.Pair) { p.At = -1 },
		"public": func(p *keywire.Pair) { p.Public = ed25519.PublicKey("short"); p.Helper = keywire.HelperID(p.Public) },
	} {
		changed := p
		change(&changed)
		if _, err := keywire.ParsePair(keywire.EncodePair(changed)); said(err) != "malformed" {
			t.Errorf("pair, %s: %s", name, said(err))
		}
	}
}

// A body may have 4,096 bytes and not one more, written and read.
func TestBodyHasItsLimitToTheByte(t *testing.T) {
	r, err := keywire.ParseRequest([]byte(load(t).Request))
	if err != nil {
		t.Fatal(err)
	}
	body, err := keywire.EncodeRequest(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Profile += strings.Repeat("n", 4096-len(body))
	full, err := keywire.EncodeRequest(r)
	if err != nil || len(full) != 4096 {
		t.Fatalf("%d bytes, %v", len(full), err)
	}
	if _, err := keywire.ParseRequest(full); err != nil {
		t.Errorf("4,096 bytes: %v", err)
	}
	r.Profile += "n"
	if _, err := keywire.EncodeRequest(r); said(err) != "malformed" {
		t.Errorf("4,097 bytes are written: %s", said(err))
	}
	if _, err := keywire.ParseRequest([]byte(strings.Replace(string(full), `"profile":"`, `"profile":"n`, 1))); said(err) != "malformed" {
		t.Errorf("4,097 bytes are read: %s", said(err))
	}
}
