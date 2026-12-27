package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// MCPReference renders docs/reference/mcp-tools.md from the tools the
// server's /api/mcp registers, read back over an in-memory MCP session so the
// descriptions and arguments are exactly what agents see.
func MCPReference() string {
	tools, err := listTools()
	if err != nil {
		fail(err)
	}
	local := mcptools.ToolNames(false)
	var b strings.Builder
	b.WriteString("The tools `cadenza mcp` (on your machine) and the server's `/api/mcp` endpoint offer. " +
		"They are the [CLI](cli.md)'s agent commands as MCP tools. `/api/mcp` also offers `upload`, for agents with " +
		"no CLI and no local files. See [Use Cadenza over MCP](" + siteURL + "agents/mcp/).\n\n")
	b.WriteString("Every tool returns JSON text. A failed call returns the error text with `isError` set.\n")
	for _, t := range tools {
		where := "`cadenza mcp` and `/api/mcp`"
		if !slices.Contains(local, t.Name) {
			where = "`/api/mcp` only"
		}
		b.WriteString("\n## " + t.Name + "\n\n" + fencedExample(t.Description) + "\n\nOffered by " + where + ".\n")
		if rows := argumentRows(t.InputSchema); len(rows) > 0 {
			b.WriteString("\n" + table([]string{"Argument", "Type", "Required", "What it is"}, rows))
		} else {
			b.WriteString("\nNo arguments.\n")
		}
		if t.Name == "post" {
			b.WriteString("\nTo link two pages, pass this as `data` without a template:\n\n```json\n" + template.LayoutExample + "\n```\n")
		}
	}
	return page("MCP tools", "The tools Cadenza offers over MCP, their arguments and where each is offered, generated from the code.", b.String())
}

// fencedExample puts the JSON example a description ends with into a code
// block, so the page shows it as written and never as links.
func fencedExample(description string) string {
	const mark = "Example: {"
	i := strings.LastIndex(description, mark)
	if i < 0 {
		return description
	}
	at := i + len(mark) - 1
	return description[:at-1] + "\n\n```json\n" + description[at:] + "\n```"
}

// listTools registers the remote tool set on a server and lists it as an
// MCP client would. The backend is never called.
func listTools() ([]*mcp.Tool, error) {
	ctx := context.Background()
	server := mcp.NewServer(&mcp.Implementation{Name: "cadenza", Version: "reference"}, nil)
	mcptools.Register(server, nil, true)
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = ss.Close() }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "cadenza-gen", Version: "reference"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = cs.Close() }()
	res, err := cs.ListTools(ctx, nil)
	if err != nil {
		return nil, err
	}
	order := mcptools.ToolNames(true)
	slices.SortFunc(res.Tools, func(a, b *mcp.Tool) int { return slices.Index(order, a.Name) - slices.Index(order, b.Name) })
	return res.Tools, nil
}

// schema is the part of a tool's JSON Schema the reference shows.
type schema struct {
	Properties map[string]struct {
		Type        any    `json:"type"`
		Description string `json:"description"`
		Items       *struct {
			Type any `json:"type"`
		} `json:"items"`
	} `json:"properties"`
	Required []string `json:"required"`
}

// argumentRows lists a tool's arguments, required ones first.
func argumentRows(inputSchema any) [][]string {
	raw, err := json.Marshal(inputSchema)
	if err != nil {
		fail(err)
	}
	var s schema
	if err := json.Unmarshal(raw, &s); err != nil {
		fail(err)
	}
	names := make([]string, 0, len(s.Properties))
	for n := range s.Properties {
		names = append(names, n)
	}
	slices.SortFunc(names, func(a, b string) int {
		ra, rb := slices.Contains(s.Required, a), slices.Contains(s.Required, b)
		if ra != rb {
			if ra {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	rows := make([][]string, len(names))
	for i, n := range names {
		p := s.Properties[n]
		typ := typeName(p.Type)
		if p.Items != nil {
			typ = "array of " + typeName(p.Items.Type)
		}
		required := "no"
		if slices.Contains(s.Required, n) {
			required = "yes"
		}
		rows[i] = []string{code(n), typ, required, p.Description}
	}
	return rows
}

// typeName shows a JSON Schema type, which may be a list such as
// ["null", "object"].
func typeName(t any) string {
	switch v := t.(type) {
	case string:
		return v
	case []any:
		var parts []string
		for _, p := range v {
			if s, ok := p.(string); ok && s != "null" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " or ")
	default:
		return "any"
	}
}
