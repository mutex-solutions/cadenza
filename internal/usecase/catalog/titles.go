package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// setTitle gives a definition the title somebody typed, if they did, and
// leaves it without the spaces around it, or with none where it says there is
// none. A wrong one stays for the check. It says whether the definition said
// anything about a title.
func setTitle(obj map[string]json.RawMessage, typed *string) bool {
	if typed != nil {
		obj["title"], _ = json.Marshal(*typed)
	}
	if obj["title"] == nil {
		return false
	}
	var s *string
	if json.Unmarshal(obj["title"], &s) != nil {
		return true
	}
	if s == nil || strings.TrimSpace(*s) == "" {
		delete(obj, "title")
	} else if t, ok := kernel.CatalogTitle(*s); ok {
		obj["title"], _ = json.Marshal(t)
	}
	return true
}

// called names an entry to a person who may know either.
func (e Entry) called() string {
	if e.Title == "" {
		return e.Name
	}
	return fmt.Sprintf("“%s” (%s)", e.Title, e.Name)
}

// keepTitle gives a definition that says nothing about a title the one of the
// version in use. A CLI or app from before titles, and an agent that changes
// something else, would take it away without knowing.
func (c *Check) keepTitle(rows []catalogdomain.Stored, inUse int) {
	title := ""
	for _, row := range rows {
		if row.Version == inUse {
			title = template.DefinitionTitle(row.Definition)
		}
	}
	var obj map[string]json.RawMessage
	if !c.untitled || title == "" || json.Unmarshal(c.Definition, &obj) != nil {
		return
	}
	obj["title"], _ = json.Marshal(title)
	raw, err := json.Marshal(obj)
	if err != nil || len(raw) > template.MaxDataBytes {
		return
	}
	c.Definition, c.Entry.Title, c.untitled = raw, title, false
}

// blockTitles are the titles of the owner's blocks in a stored template, each
// as in the version the template keeps.
func (s *Service) blockTitles(ctx context.Context, owner kernel.OwnerID, row *catalogdomain.Stored) map[string]string {
	d, err := template.ParseDefinitionWith(row.Definition, anyBlock)
	if err != nil {
		return nil
	}
	var titles map[string]string
	lookup := madeWith(ctx, s.repo, owner, row)
	for _, name := range customBlocks(d) {
		if b, _, ok := lookup(name); ok && b.Title != "" {
			if titles == nil {
				titles = map[string]string{}
			}
			titles[name] = b.Title
		}
	}
	return titles
}
