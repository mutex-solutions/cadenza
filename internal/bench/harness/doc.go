// Package harness runs Cadenza's real server in this process behind a real
// HTTP listener and measures it: latency per action under concurrent agents
// and readers, queries, CPU and memory per action, load capacity, overload
// and recovery, and a soak for leaks (ADR-0018).
package harness
