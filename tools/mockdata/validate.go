package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// validateSchema checks raw JSON against schema.json.
func validateSchema(raw []byte) error {
	sb, err := embedded.ReadFile("schema.json")
	if err != nil {
		return err
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(sb, &s); err != nil {
		return fmt.Errorf("schema.json: %w", err)
	}
	rs, err := s.Resolve(nil)
	if err != nil {
		return fmt.Errorf("schema.json: %w", err)
	}
	var inst any
	if err := json.Unmarshal(raw, &inst); err != nil {
		return err
	}
	return rs.Validate(inst)
}

// refs collects a world's keys and the problems with them.
type refs struct {
	keys map[string]map[string]bool
	errs []string
}

func (r *refs) add(kind, k string) {
	if r.keys[kind] == nil {
		r.keys[kind] = map[string]bool{}
	}
	if r.keys[kind][k] {
		r.errs = append(r.errs, fmt.Sprintf("%s key %q is used twice", kind, k))
	}
	r.keys[kind][k] = true
}

func (r *refs) must(kind, k, where string, i int) {
	if k != "" && !r.keys[kind][k] {
		r.errs = append(r.errs, fmt.Sprintf("%s[%s]: no %s %q", where, strconv.Itoa(i), kind, k))
	}
}

// check finds references to keys that don't exist, which the schema can't.
func (w *World) check() error {
	r := &refs{keys: map[string]map[string]bool{}}
	w.addKeys(r)
	w.checkOwned(r)
	w.checkLinks(r)
	if len(w.Members) > 0 && w.Server.Mode != "public" {
		r.errs = append(r.errs, "members need server.mode public")
	}
	if len(r.errs) > 0 {
		return fmt.Errorf("%s", strings.Join(r.errs, "; "))
	}
	return nil
}

func (w *World) addKeys(r *refs) {
	for _, m := range w.Machines {
		r.add("machine", m.Key)
	}
	for _, s := range w.Sessions {
		r.add("session", s.Key)
	}
	for _, a := range expand(w.Artifacts) {
		r.add("artifact", a.Key)
	}
	for _, u := range w.Uploads {
		r.add("artifact", u.Key)
	}
	for _, c := range w.Canvases {
		r.add("artifact", c.Key)
	}
	for _, m := range w.Members {
		r.add("member", m.Key)
	}
	for _, h := range w.ShareHosts {
		r.add("host", h.Key)
	}
}

// checkOwned: what sessions and readers point at.
func (w *World) checkOwned(r *refs) {
	for i, s := range w.Sessions {
		r.must("machine", s.Machine, "sessions", i)
	}
	for i, a := range w.Artifacts {
		r.must("session", a.Session, "artifacts", i)
	}
	for i, u := range w.Uploads {
		if u.Readers != nil {
			r.must("machine", u.Readers.Machine, "uploads", i)
		}
	}
	for i, c := range w.Canvases {
		if c.Readers != nil {
			r.must("machine", c.Readers.Machine, "canvases", i)
		}
	}
}

// checkLinks: requests, grants, mutes, copies, shares, reports and received.
func (w *World) checkLinks(r *refs) {
	for i, x := range w.AccessRequests {
		r.must("session", x.Session, "access_requests", i)
		r.must("artifact", x.Artifact, "access_requests", i)
	}
	for i, g := range w.Grants {
		r.must("artifact", g.Artifact, "grants", i)
		r.must("session", g.Session, "grants", i)
		r.must("machine", g.Machine, "grants", i)
	}
	for i, m := range w.Mutes {
		r.must("session", m.Session, "mutes", i)
		r.must("machine", m.Machine, "mutes", i)
	}
	for i, c := range w.Copies {
		r.must("artifact", c.Artifact, "copies", i)
		r.must("host", c.Host, "copies", i)
	}
	for i, s := range w.AgentShares {
		r.must("session", s.Session, "agent_shares", i)
		r.must("artifact", s.Artifact, "agent_shares", i)
	}
	for i, x := range w.Reports {
		r.must("artifact", x.Artifact, "reports", i)
	}
	for i, x := range w.Received {
		r.must("member", x.From, "received", i)
	}
}
