package httpapi

import (
	"net/http"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// checkParams refuses path ids and query values that no store can hold or
// compare: invalid UTF-8 and NUL bytes (Postgres fails on them with a
// server error) and over-long values. It runs for every endpoint, so a
// handler never has to remember to.
func checkParams(e spec.Endpoint, r *http.Request) error {
	for _, name := range pathParams(e.Path) {
		if err := kernel.CheckText(name, r.PathValue(name), kernel.MaxIDBytes); err != nil {
			return err
		}
	}
	for name, values := range r.URL.Query() {
		for _, v := range values {
			if err := kernel.CheckText(name, v, kernel.MaxParamBytes); err != nil {
				return err
			}
		}
	}
	return nil
}

// pathParams lists the {name} parts of a route pattern.
func pathParams(path string) []string {
	var names []string
	for _, part := range strings.Split(path, "/") {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			names = append(names, strings.TrimSuffix(strings.Trim(part, "{}"), "..."))
		}
	}
	return names
}
