// Command cadenza-bench measures the Cadenza server: it builds and
// caches a realistic library, runs the real server in process, times every
// action at p50/p95/p99 under load, checks server health, and compares a
// change against main.
//
//	cadenza-bench gen [-artifacts N]           build (or find) the cached data set
//	cadenza-bench run -tier quick -o run.json  measure; exits 1 on a budget or health failure
//	cadenza-bench compare -base 'b*.json' -head 'h*.json' [-md comment.md]
//	                                           judge head against base; exits 1 on a regression
//	cadenza-bench serve [-artifacts N]         keep a made-up library up, for a browser to measure
//	cadenza-bench prune [-unused-for 2h]       drop cached data sets no recent run used
package main
