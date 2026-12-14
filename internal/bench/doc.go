// Package bench is the home of Cadenza's server benchmarks (ADR-0018). The
// work is split by job:
//
//   - dataset builds a realistic library through the real services and caches it;
//   - sqlcount wraps the database driver to count and time queries;
//   - harness runs an in-process server and measures every action over HTTP;
//   - stats holds the statistics (quantiles, Mann-Whitney, slopes);
//   - budget holds the per-action budgets;
//   - compare judges a change against main and writes the PR comment.
//
// cmd/cadenza-bench is the command that drives them.
package bench
