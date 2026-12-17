package main

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/template"
)

// TemplatesReference renders docs/reference/templates.md from the built-in
// templates and the blocks custom templates are made of.
func TemplatesReference() string {
	var b strings.Builder
	b.WriteString("The templates every server has, their slots and an example of each, and the blocks a " +
		"[custom template](" + siteURL + "agents/custom-templates/) is built from. `cadenza templates <name>` prints the same " +
		"for one template, including your custom ones.\n\n")
	b.WriteString("Fill a template with `cadenza post --title <title> --template <name> --data <json>`, for example " +
		"`cadenza post --title \"Checkout redesign\" --template ui-change --data @data.json`. A file slot takes " +
		"`{\"file\": \"./path\"}`.\n\n## Built-in templates\n\n")
	defs := template.Builtins()
	rows := make([][]string, len(defs))
	for i, d := range defs {
		rows[i] = []string{"[" + code(d.Name) + "](#" + d.Name + ")", d.UseFor}
	}
	b.WriteString(table([]string{"Template", "Use it for"}, rows))
	for _, d := range defs {
		b.WriteString(templateSection(d))
	}
	b.WriteString("\n## Blocks\n\nEach slot holds one block. A custom template names a block for each of its slots.\n\n")
	var blockRows [][]string
	for _, bl := range template.Blocks() {
		blockRows = append(blockRows, []string{code(string(bl)), code(bl.Shape())})
	}
	b.WriteString(table([]string{"Block", "What a slot of it holds"}, blockRows))
	return page("Templates", "The built-in templates, their slots and examples, and the blocks custom templates use, generated from the code.", b.String())
}

// templateSection is one built-in template: what it is for, its slots, its
// question or review, and its example data.
func templateSection(d template.Definition) string {
	var b strings.Builder
	b.WriteString("\n### " + d.Name + "\n\n" + d.UseFor + "\n\n")
	rows := make([][]string, len(d.Slots))
	for i, s := range d.Slots {
		required := "no"
		if s.Required {
			required = "yes"
		}
		rows[i] = []string{code(s.Name), code(string(s.Block)), required, s.Hint}
	}
	b.WriteString(table([]string{"Slot", "Block", "Required", "What goes in it"}, rows))
	if d.Ask != nil {
		b.WriteString("\nPosting it also asks a question; the choices come from `" + d.Ask.FromSlot + "`.\n")
	}
	if d.Review {
		b.WriteString("\nPosting it asks for your review.\n")
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, d.Example, "", "  "); err != nil {
		fail(err)
	}
	b.WriteString("\nExample `--data`:\n\n```json\n" + pretty.String() + "\n```\n")
	return b.String()
}
