// Package changes decides which parts of CI a change needs (ADR-0019: only
// run what changed). It maps the paths a pull request touches to areas; the
// CI workflow runs the jobs of each area that is set. The command is
// `cadenza-check changes`.
package changes
