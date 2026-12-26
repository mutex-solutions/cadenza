package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

func cli(t *testing.T, env map[string]string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(context.Background(), args, &out, &errOut, func(k string) string { return env[k] })
	return code, out.String(), errOut.String()
}

func TestMCPLoadRejectsNoWorkers(t *testing.T) {
	if code, _, msg := cli(t, nil, "mcp", "-agents", "0"); code != exitUsage || !strings.Contains(msg, "-agents must be positive") {
		t.Fatalf("mcp: %d %s", code, msg)
	}
}

func TestUsage(t *testing.T) {
	if code, _, _ := cli(t, nil); code != exitUsage {
		t.Fatalf("no command: %d", code)
	}
	if code, _, msg := cli(t, nil, "frobnicate"); code != exitUsage || !strings.Contains(msg, "unknown command") {
		t.Fatalf("unknown command: %d %s", code, msg)
	}
	if code, _, _ := cli(t, nil, "compare"); code != exitUsage {
		t.Fatalf("compare without -head: %d", code)
	}
	if code, _, msg := cli(t, nil, "run", "-tier", "huge"); code != exitUsage || !strings.Contains(msg, "unknown tier") {
		t.Fatalf("bad tier: %d %s", code, msg)
	}
	if code, _, msg := cli(t, nil, "run", "-engine", "both"); code != exitUsage || !strings.Contains(msg, "CADENZA_TEST_POSTGRES") {
		t.Fatalf("both without postgres: %d %s", code, msg)
	}
	if code, _, msg := cli(t, nil, "run", "-inject-slow", "nope=1ms"); code != exitUsage || !strings.Contains(msg, "no spec endpoint") {
		t.Fatalf("bad fault: %d %s", code, msg)
	}
}

func TestPostgresEngineNeedsDestructiveOptIn(t *testing.T) {
	e := cmdEnv{getenv: func(k string) string {
		if k == "CADENZA_TEST_POSTGRES" {
			return "postgres://localhost:5432/cadenza_bench"
		}
		return ""
	}}
	engs, err := e.engines("postgres", false)
	if err != nil || len(engs) != 1 || engs[0].AllowDestructive {
		t.Fatalf("without opt-in: %+v %v", engs, err)
	}
	engs, err = e.engines("postgres", true)
	if err != nil || !engs[0].AllowDestructive {
		t.Fatalf("with flag: %+v %v", engs, err)
	}
	e.getenv = func(k string) string {
		switch k {
		case "CADENZA_TEST_POSTGRES":
			return "postgres://localhost:5432/cadenza_bench"
		case "CADENZA_BENCH_ALLOW_DESTRUCTIVE":
			return "1"
		}
		return ""
	}
	engs, err = e.engines("postgres", false)
	if err != nil || !engs[0].AllowDestructive {
		t.Fatalf("with env: %+v %v", engs, err)
	}
}

func TestGenBuildsThenReusesTheCache(t *testing.T) {
	env := map[string]string{"CADENZA_BENCH_CACHE": t.TempDir()}
	code, out, msg := cli(t, env, "gen", "-artifacts", "30")
	if code != exitOK || !strings.Contains(out, "30 artifacts") || !strings.Contains(out, "from cache: false") {
		t.Fatalf("first gen: %d %s %s", code, out, msg)
	}
	if _, out, _ = cli(t, env, "gen", "-artifacts", "30"); !strings.Contains(out, "from cache: true") {
		t.Fatalf("second gen: %s", out)
	}
}

func writeRun(t *testing.T, path string, p99 float64) {
	t.Helper()
	r := result.Run{Schema: result.Schema, Tier: "quick", Engines: []result.Engine{{Name: "sqlite",
		Health:  result.Health{Settled: true},
		Actions: []result.Action{{Name: "thread-view", Latency: stats.Summary{N: 100, P50: p99 / 3, P95: p99 / 2, P99: p99}}}}}}
	if err := result.Write(path, r); err != nil {
		t.Fatal(err)
	}
}

func TestCompareWritesTheCommentAndFailsOnRegression(t *testing.T) {
	dir := t.TempDir()
	for i, v := range []float64{1.0, 1.1, 0.9, 1.05, 0.95} {
		writeRun(t, filepath.Join(dir, "base-"+string(rune('a'+i))+".json"), v)
		writeRun(t, filepath.Join(dir, "same-"+string(rune('a'+i))+".json"), v+0.01)
		writeRun(t, filepath.Join(dir, "slow-"+string(rune('a'+i))+".json"), v+12)
	}
	md := filepath.Join(dir, "comment.md")
	code, out, _ := cli(t, nil, "compare", "-base", filepath.Join(dir, "base-*.json"), "-head", filepath.Join(dir, "same-*.json"), "-md", md)
	if code != exitOK || !strings.Contains(out, "✅") {
		t.Fatalf("same: %d %s", code, out)
	}
	if b, err := os.ReadFile(md); err != nil || !strings.HasPrefix(string(b), "<!-- cadenza-bench -->") {
		t.Fatalf("comment file: %v", err)
	}
	code, out, _ = cli(t, nil, "compare", "-base", filepath.Join(dir, "base-*.json"), "-head", filepath.Join(dir, "slow-*.json"))
	if code != exitFailed || !strings.Contains(out, "thread-view p95 regressed") {
		t.Fatalf("slow: %d %s", code, out)
	}
	if code, _, msg := cli(t, nil, "compare", "-head", filepath.Join(dir, "none-*.json")); code != exitError || !strings.Contains(msg, "no result files") {
		t.Fatalf("no head files: %d %s", code, msg)
	}
}

// writeNight writes a nightly run on day: thread-view's p99 moves, its p50
// and library's stay, so the runner's speed stays the same.
func writeNight(t *testing.T, path string, day int, p99 float64) {
	t.Helper()
	r := result.Run{Schema: result.Schema, Tier: "full", Started: fmt.Sprintf("2026-12-%02dT03:23:00Z", day),
		Engines: []result.Engine{{Name: "sqlite", Health: result.Health{Settled: true}, Actions: []result.Action{
			{Name: "thread-view", Latency: stats.Summary{N: 1000, P50: 0.3, P95: 0.5, P99: p99}},
			{Name: "library", Latency: stats.Summary{N: 1000, P50: 4, P95: 6, P99: 7}}}}}}
	if err := result.Write(path, r); err != nil {
		t.Fatal(err)
	}
}

func TestCompareWithHistoryFailsOnANightlyP99RegressionTwoNightsRunning(t *testing.T) {
	dir := t.TempDir()
	for i, v := range []float64{1.0, 1.2, 0.9} {
		writeNight(t, filepath.Join(dir, "night-"+string(rune('a'+i))+".json"), i+1, v)
	}
	writeNight(t, filepath.Join(dir, "steady.json"), 4, 1.1)
	writeNight(t, filepath.Join(dir, "slower.json"), 4, 4)
	hist := filepath.Join(dir, "night-*.json")
	if code, out, _ := cli(t, nil, "compare", "-head", filepath.Join(dir, "steady.json"), "-history", hist); code != exitOK {
		t.Fatalf("steady night: %d %s", code, out)
	}
	code, out, _ := cli(t, nil, "compare", "-head", filepath.Join(dir, "slower.json"), "-history", hist)
	if code != exitOK || !strings.Contains(out, "thread-view p99 is above the last 3 nights tonight only") {
		t.Fatalf("first slower night: %d %s", code, out)
	}
	writeNight(t, filepath.Join(dir, "night-d.json"), 4, 4)
	writeNight(t, filepath.Join(dir, "slower.json"), 5, 4.2)
	code, out, _ = cli(t, nil, "compare", "-head", filepath.Join(dir, "slower.json"), "-history", hist)
	if code != exitFailed || !strings.Contains(out, "thread-view p99 regressed since the last 4 nights, two nights running") {
		t.Fatalf("second slower night: %d %s", code, out)
	}
}

func TestCompareFailsOnLostRuns(t *testing.T) {
	dir := t.TempDir()
	for i, v := range []float64{1, 1.1, 0.9} {
		writeRun(t, filepath.Join(dir, "head-"+string(rune('a'+i))+".json"), v)
	}
	code, out, _ := cli(t, nil, "compare", "-head", filepath.Join(dir, "head-*.json"), "-min-runs", "5")
	if code != exitFailed || !strings.Contains(out, "only 3 of 5 runs of this change") {
		t.Fatalf("lost runs: %d %s", code, out)
	}
	code, out, _ = cli(t, nil, "compare", "-head", filepath.Join(dir, "head-*.json"), "-min-runs", "3", "-base-required",
		"-base", filepath.Join(dir, "base-*.json"))
	if code != exitFailed || !strings.Contains(out, "only 0 of 3 runs of main") {
		t.Fatalf("lost main runs: %d %s", code, out)
	}
}

func TestPrune(t *testing.T) {
	env := map[string]string{"CADENZA_BENCH_CACHE": t.TempDir()}
	if code, _, _ := cli(t, env, "gen", "-artifacts", "20"); code != exitOK {
		t.Fatal("gen failed")
	}
	if code, out, _ := cli(t, env, "prune"); code != exitOK || out != "" {
		t.Fatalf("pruned a set just used: %d %q", code, out)
	}
	if code, out, _ := cli(t, env, "prune", "-unused-for", "-1s"); code != exitOK || !strings.Contains(out, "removed schema-") {
		t.Fatalf("prune: %d %q", code, out)
	}
	if code, _, _ := cli(t, env, "prune", "-bogus"); code != exitUsage {
		t.Fatal("bad flag accepted")
	}
}

func TestReadRunsRejectsOtherFormats(t *testing.T) {
	p := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(p, []byte(`{"schema": 99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readRuns(p); err == nil || !strings.Contains(err.Error(), "format 99") {
		t.Fatalf("err %v", err)
	}
}
