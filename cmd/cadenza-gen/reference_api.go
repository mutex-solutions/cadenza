package main

import (
	"reflect"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// apiSections are the reference's sections: who may call, in order.
var apiSections = []struct {
	auth  spec.Auth
	title string
	about string
}{
	{spec.AuthSession, "Agent calls", "An agent session key (`Authorization: Bearer cz_sk_…`)."},
	{spec.AuthAny, "Agent or owner calls", "An agent session key or a signed-in person."},
	{spec.AuthMachine, "Machine calls", "A paired machine's key, which can only make session keys."},
	{spec.AuthOwner, "App calls", "A signed-in person: the web and phone apps."},
	{spec.AuthHostKey, "Share host calls", "Another server publishing copies with a host key."},
	{spec.AuthNone, "Public calls", "No credentials."},
}

// APIReference renders docs/reference/api.md from spec.Endpoints.
func APIReference() string {
	var b strings.Builder
	b.WriteString("Every HTTP call the server answers under `/api/v1/`, generated from the spec. The web and phone apps, " +
		"the CLI and MCP all use these calls. Bodies and answers are JSON; the type names are in " +
		"`client/packages/app-transport/src/api.gen.ts`.\n\n")
	b.WriteString("An error answer is `{\"error\": {\"kind\", \"message\", \"request_id\"}}`, plus `fix` inside `error` " +
		"when a fix is known ([Errors and exit codes](errors.md)). Every answer carries `" + spec.HeaderRequestID + "`.\n\n")
	b.WriteString("**Guard** says what the call may reach beyond who may call it: `artifact` and `listed` go through the " +
		"permission check, `owner-only` is your own account, `admin` is the server's settings, `shared` is an artifact " +
		"of your own or one shared with you as itself, with the least role it needs.\n")
	for _, s := range apiSections {
		var rows [][]string
		for _, e := range spec.Endpoints {
			if e.Auth == s.auth {
				rows = append(rows, []string{code(e.Name), code(e.Method + " " + e.Path), guardCell(e), e.Summary,
					typeOf(e.Input, e.Query), typeOf(e.Output, nil)})
			}
		}
		if len(rows) == 0 {
			continue
		}
		b.WriteString("\n## " + s.title + "\n\n" + s.about + "\n\n")
		b.WriteString(table([]string{"Call", "Method and path", "Guard", "What it does", "Sends", "Answers"}, rows))
	}
	return page("HTTP API", "Every HTTP call the Cadenza server answers, who may call it and what it sends and answers, generated from the spec.", b.String())
}

// guardCell is the guard, with the least role a shared call needs.
func guardCell(e spec.Endpoint) string {
	if e.Role == "" {
		return string(e.Guard)
	}
	return string(e.Guard) + ", " + e.Role
}

// typeOf names a body's or query's type; a query is marked as one.
func typeOf(body, query any) string {
	var parts []string
	if body != nil {
		parts = append(parts, code(reflect.TypeOf(body).Name()))
	}
	if query != nil {
		parts = append(parts, code(reflect.TypeOf(query).Name())+" (query)")
	}
	return strings.Join(parts, ", ")
}
