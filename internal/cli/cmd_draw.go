package cli

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strconv"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const drawFix = "cadenza draw ID VERSION changes.json"

func cmdDraw(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("draw", args)
	if err != nil {
		return err
	}
	if len(f.pos) != 3 {
		return kernel.Invalid("draw needs an artifact, version and changes").WithFix("%s", drawFix)
	}
	v, err := strconv.Atoi(f.pos[1])
	if err != nil || v < 1 {
		return kernel.Invalid("use the version from cadenza open ID")
	}
	b, err := a.readChanges(f.pos[2])
	if err != nil {
		return err
	}
	in, err := drawChanges(redactJSON(b))
	if err != nil {
		return err
	}
	in.BaseVersion = v
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	out, err := c.draw(ctx, f.pos[0], in)
	if err != nil {
		return err
	}
	return a.print(out)
}

// readChanges reads the changes file of draw.
func (a *App) readChanges(path string) (json.RawMessage, error) {
	b, err := os.ReadFile(a.abs(path))
	if err != nil {
		return nil, kernel.Invalid("can't read the changes: %v", err).WithFix("%s", drawFix)
	}
	if b, err = utf8JSON(path, b); err != nil {
		return nil, err
	}
	if !json.Valid(b) {
		return nil, kernel.Invalid("%s is not one JSON object", path).
			WithFix(`put add, set and remove together in one object, {"add": […], "set": […], "remove": […]}, then run %s`, drawFix)
	}
	return b, nil
}

// drawChanges reads add, set and remove. An agent that got the form wrong
// hears which part, with one that works.
func drawChanges(b json.RawMessage) (spec.DrawInput, error) {
	const fix = "write it like this: %s"
	var in spec.DrawInput
	var parts map[string]json.RawMessage
	if err := json.Unmarshal(b, &parts); err != nil || parts == nil {
		return in, kernel.Invalid("the changes must be one JSON object with add, set or remove").WithFix(fix, spec.DrawExample)
	}
	for _, name := range slices.Sorted(maps.Keys(parts)) {
		var to any
		want := "a list of shapes"
		switch name {
		case "add":
			to = &in.Add
		case "set":
			to = &in.Set
		case "remove":
			to, want = &in.Remove, "a list of ids"
		default:
			return in, kernel.Invalid("the changes have no %q; they take add, set and remove", name).WithFix(fix, spec.DrawExample)
		}
		if json.Unmarshal(parts[name], to) != nil {
			return in, kernel.Invalid("%q must be %s", name, want).WithFix(fix, spec.DrawExample)
		}
	}
	return in, nil
}

func (c *client) draw(ctx context.Context, id string, in spec.DrawInput) (spec.NoteSaved, error) {
	var out spec.NoteSaved
	v, err := c.version(ctx)
	if err != nil {
		return out, err
	}
	if !slices.Contains(v.Features, spec.FeatureDrawings) {
		return out, kernel.Invalid("this server does not support drawings").WithFix("ask the administrator to update the server")
	}
	err = c.call(ctx, "draw", map[string]string{"id": id}, nil, in, &out)
	if err == nil {
		c.rememberVersion(id, out.Version)
	}
	return out, err
}

func (b *localBackend) Draw(ctx context.Context, id string, in spec.DrawInput) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.draw(ctx, id, in)
}
