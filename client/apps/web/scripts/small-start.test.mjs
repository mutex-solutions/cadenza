// @vitest-environment node
import { copyFile, mkdtemp, readFile, rm, stat, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, expect, it } from "vitest";
import { smallStart } from "./small-start.mjs";

let dir;
beforeEach(async () => void (dir = await mkdtemp(join(tmpdir(), "start-"))));
afterEach(() => rm(dir, { recursive: true, force: true }));
const run = () => smallStart().writeBundle({ dir });

it("leaves out comments and long names, and keeps what other files read", async () => {
  await copyFile(join(import.meta.dirname, "../public/start.js"), join(dir, "start.js"));
  const before = (await stat(join(dir, "start.js"))).size;
  await run();
  const code = await readFile(join(dir, "start.js"), "utf8");
  expect(code.length).toBeLessThan(before * 0.6);
  expect(code).not.toContain("// ");
  for (const name of ["cadenzaDropped", "files", "start", "stop"]) expect(code).toContain(name);
  expect(() => new Function(code)).not.toThrow();
});

it("stops the build when the file can't be read as a script", async () => {
  await writeFile(join(dir, "start.js"), "(() => {");
  await expect(run()).rejects.toThrow("start.js can't be made smaller");
});
