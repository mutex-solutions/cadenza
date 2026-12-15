// Package citime tracks CI time as a budget (ADR-0019: a pull request gets
// all its results in about 10 minutes). It reads recent CI runs as the
// GitHub API lists them and reports the median and slowest wall-clock
// times. The command is `cadenza-check ci-time`.
package citime
