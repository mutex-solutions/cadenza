package mcptools

import (
	"errors"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A template an agent changes waits for the owner's choice. The CLI and both
// tool transports say so when it is added, and when a post needs it too early.

func templateWaits(name string, version int) string {
	return fmt.Sprintf("version %d of %q waits until your human chooses it in Templates; until then posts can't use it", version, name)
}

// TemplateAnswer is out, with what an added template that waits still needs.
func TemplateAnswer(out spec.MakeTemplateOutput) any {
	if !out.Waits {
		return out
	}
	return struct {
		spec.MakeTemplateOutput
		Next string `json:"next"`
	}{out, templateWaits(out.Name, out.Version) + ". Tell your human if a post needs it"}
}

// templateAdded is TemplateAnswer for what a backend returned.
func templateAdded(out any, err error) (any, error) {
	if t, ok := out.(spec.MakeTemplateOutput); ok && err == nil {
		return TemplateAnswer(t), nil
	}
	return out, err
}

// TemplateRefusal is err, which refused data for template t, with the version
// that waits: the data may be made for that one.
func TemplateRefusal(err error, t spec.TemplateInfo) error {
	var e *kernel.Error
	if t.Waiting == 0 || !errors.As(err, &e) || e.Kind != kernel.KindInvalid {
		return err
	}
	fix := templateWaits(t.Name, t.Waiting)
	if e.Fix != "" {
		fix = e.Fix + "; " + fix
	}
	return e.WithFix("%s", fix)
}
