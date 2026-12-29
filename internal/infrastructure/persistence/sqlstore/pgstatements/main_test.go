package main

import (
	"strings"
	"testing"
)

const query = "package db\n\nconst getOne = `-- name: GetOne :one\nSELECT a FROM t WHERE id = %s\n`\n\nfunc (q *Queries) GetOne(id string) {}\n"

func file(arg string) map[string]string {
	return map[string]string{"t.sql.go": strings.Replace(query, "%s", arg, 1)}
}

func TestPostgresKeepsItsSQLUnderTheQuerysName(t *testing.T) {
	src, err := statements(file("?1"), file("$1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`case "GetOne":`, "WHERE id = $1"} {
		if !strings.Contains(string(src), want) {
			t.Errorf("no %q in:\n%s", want, src)
		}
	}
}

func TestGoThatDiffersBetweenTheEnginesIsRefused(t *testing.T) {
	other := file("$1")
	other["t.sql.go"] = strings.Replace(other["t.sql.go"], "id string", "id int64", 1)
	if _, err := statements(file("?1"), other); err == nil || !strings.Contains(err.Error(), "t.sql.go") {
		t.Fatalf("got %v, want an error that names the file", err)
	}
}

func TestOnlyTheOrderOfAModelsFieldsMayDiffer(t *testing.T) {
	a := map[string]string{"models.go": "type T struct {\n\tA string\n\tB int64\n}\n"}
	b := map[string]string{"models.go": "type T struct {\n\tB int64\n\tA string\n}\n"}
	if _, err := statements(a, b); err != nil {
		t.Error(err)
	}
	b["models.go"] = "type T struct {\n\tB int32\n\tA string\n}\n"
	if _, err := statements(a, b); err == nil {
		t.Error("a field of another type passed")
	}
}

func TestUsingAnInvitationLocksItsSender(t *testing.T) {
	use := func(arg, where string) map[string]string {
		return map[string]string{"t.sql.go": "package db\n\nconst acceptInvite = `-- name: AcceptInvite :execrows\nUPDATE invites SET id = " + arg + " WHERE " + where + "\n`\n"}
	}
	const sender = "EXISTS (SELECT 1 FROM accounts a WHERE a.suspended_at IS NULL)"
	src, err := statements(use("?1", sender), use("$1", sender))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "a.suspended_at IS NULL FOR SHARE)") {
		t.Errorf("the sender isn't locked:\n%s", src)
	}
	if _, err := statements(use("?1", "id = 1"), use("$1", "id = 1")); err == nil || !strings.Contains(err.Error(), "AcceptInvite") {
		t.Errorf("got %v, want an error that names the query without a sender", err)
	}
}
