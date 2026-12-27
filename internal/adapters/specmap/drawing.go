package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// DrawingFromSpec maps the uploaded files and their bounds.
func DrawingFromSpec(in spec.DrawingInput) library.DrawingInput {
	return library.DrawingInput{File: in.File, PNG: in.PNG, SVG: in.SVG, SVGDark: in.SVGDark, Inside: in.Inside, Box: in.Box}
}

// DrawFromSpec maps an agent’s changes without interpreting the shapes.
func DrawFromSpec(in spec.DrawInput) library.DrawInput {
	return library.DrawInput{BaseVersion: in.BaseVersion, Add: in.Add, Set: in.Set, Remove: in.Remove}
}
