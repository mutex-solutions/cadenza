// Package permission decides what agents may read (ADR-0001, plan R6–R24,
// R69–R70): the access level, each artifact's rule and Hidden flag, explicit
// grants, access requests and mutes.
//
// Agents see what exists and read what the level or a grant allows. Policy
// is the one check: every path by which an agent reaches content asks it,
// and its zero value denies. A hidden artifact is "not found" unless a grant
// opens it, so an agent can't tell it from one that doesn't exist (ADR-0003).
// Changing the level never removes a grant.
package permission
