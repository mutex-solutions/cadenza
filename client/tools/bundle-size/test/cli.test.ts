// The whole check as CI runs it, on fake builds: measure main, then check the
// pull request's build against it.
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { run, type Paths } from "../src/cli.ts";
import { BUDGETS, indexHtml, makeDir, noise } from "./fixtures.ts";

// A small app: about 9 KB of startup script, a stylesheet and one lazy chunk.
const app = (extra = "") => ({
  "index.html": indexHtml(["assets/index-AAAAAAAA.js"], ["assets/index-BBBBBBBB.css"]),
  "assets/index-AAAAAAAA.js": `const app=${JSON.stringify(noise(12_000, 1))};${extra}`,
  "assets/index-BBBBBBBB.css": "body{margin:0}",
  "assets/Thread-CCCCCCCC.js": `export const thread=${JSON.stringify(noise(6000, 2))};`,
});

// What a planted 10 KB import adds to the startup script: an incompressible
// literal of about 10 KB after Brotli.
const PLANTED = `const planted=${JSON.stringify(noise(14_000, 3))};console.log(planted);`;

let paths: Paths;
let out: string;

beforeEach(() => {
  out = makeDir({ "budgets.json": JSON.stringify(BUDGETS), "baseline.txt": "" });
  paths = { budgets: join(out, "budgets.json"), baseline: join(out, "baseline.txt"), dist: join(out, "none") };
  vi.spyOn(console, "log").mockImplementation(() => undefined);
  vi.spyOn(console, "error").mockImplementation(() => undefined);
});

afterEach(() => vi.restoreAllMocks());

async function checkAgainstMain(head: Record<string, string>, prBody = "") {
  const base = join(out, "base.json");
  expect(await run(["measure", makeDir(app()), base], paths)).toBe(0);
  const report = join(out, "report.md");
  const code = await run(["check", "--dist", makeDir(head), "--base", base, "--report", report], paths, { PR_BODY: prBody });
  return { code, report: readFileSync(report, "utf8") };
}

describe("check against main", () => {
  it("passes an unchanged build", async () => {
    const { code, report } = await checkAgainstMain(app());
    expect(code).toBe(0);
    expect(report).toMatch(/\| initial \| (\d+\.\d KB) \| \1 \| 0 \|/);
  });

  it("fails a planted 10 KB import", async () => {
    const { code, report } = await checkAgainstMain(app(PLANTED));
    expect(code).toBe(1);
    expect(report).toMatch(/- initial files grew by 1\d\.\d KB \(more than 5 KB\)/);
    expect(console.error).toHaveBeenCalledWith(expect.stringMatching(/^FAIL initial files grew/));
  });

  it("passes the same import when the PR description explains it", async () => {
    const { code, report } = await checkAgainstMain(app(PLANTED), "Adds X.\n\nsize-growth: X is needed on the first screen\n");
    expect(code).toBe(0);
    expect(report).toContain("Growth explained in the PR: _X is needed on the first screen_");
  });

  it("fails past a budget even when growth is explained", async () => {
    const big = { ...app(), "assets/Thread-CCCCCCCC.js": `export const t=${JSON.stringify(noise(70_000, 4))};` };
    const { code, report } = await checkAgainstMain(big, "size-growth: worth it");
    expect(code).toBe(1);
    expect(report).toMatch(/- assets\/Thread\.js is 5\d\.\d KB, over its 50\.0 KB budget\./);
  });
});

describe("other commands", () => {
  it("rewrites the baseline from a build", async () => {
    const big = { ...app(), "assets/chart-DDDDDDDD.js": noise(80_000, 5) };
    expect(await run(["baseline", "--dist", makeDir(big)], paths)).toBe(0);
    expect(readFileSync(paths.baseline, "utf8")).toMatch(/\nassets\/chart\.js \d+\n$/);
    expect(await run(["check", "--dist", makeDir(big), "--report", join(out, "r.md")], paths)).toBe(0);
  });

  it("compresses a build in place", async () => {
    const dist = makeDir(app());
    expect(await run(["compress", dist], paths)).toBe(0);
    expect(readFileSync(join(dist, "assets/index-AAAAAAAA.js.br")).length).toBeGreaterThan(0);
  });

  it("prunes only a folder it is given", async () => {
    const dist = makeDir(app());
    await run(["compress", dist], paths);
    expect(await run(["prune"], paths)).toBe(2);
    expect(await run(["prune", dist], paths)).toBe(0);
    expect(existsSync(join(dist, "assets/index-AAAAAAAA.js"))).toBe(false);
    expect(existsSync(join(dist, "assets/index-AAAAAAAA.js.gz"))).toBe(true);
  });

  it("checks the phone's sizes and refuses missing ones", async () => {
    expect(await run(["phone", "--bundle", "1508944", "--apk", "12647919"], paths)).toBe(0);
    expect(await run(["phone", "--bundle", String(4 * 1024 * 1024), "--apk", "1"], paths)).toBe(1);
    expect(await run(["phone", "--apk", "1"], paths)).toBe(2);
  });

  it("prints usage for an unknown command", async () => {
    expect(await run(["nope"], paths)).toBe(2);
  });

  it("reads budgets from the file", async () => {
    writeFileSync(paths.budgets, JSON.stringify({ ...BUDGETS, web: { ...BUDGETS.web, initialJsKB: 1 } }));
    expect(await run(["check", "--dist", makeDir(app()), "--report", join(out, "r.md")], paths)).toBe(1);
  });
});
