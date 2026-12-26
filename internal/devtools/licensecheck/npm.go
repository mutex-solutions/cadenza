package licensecheck

import (
	"encoding/json"
	"fmt"
)

// ParsePnpm reads the output of `pnpm licenses list --json`: licence → the
// packages under it.
func ParsePnpm(raw []byte) ([]Dep, error) {
	var byLicence map[string][]struct {
		Name     string   `json:"name"`
		Versions []string `json:"versions"`
		Paths    []string `json:"paths"`
	}
	if err := json.Unmarshal(raw, &byLicence); err != nil {
		return nil, fmt.Errorf("read pnpm licences: %w", err)
	}
	var deps []Dep
	for licence, pkgs := range byLicence {
		for _, p := range pkgs {
			for i, v := range p.Versions {
				d := Dep{Ecosystem: "npm", Name: p.Name, Version: v, License: licence}
				if len(p.Paths) == len(p.Versions) {
					d.Dir = p.Paths[i]
				}
				deps = append(deps, d)
			}
		}
	}
	return deps, nil
}
