import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { brotliDecompressSync, gunzipSync } from "node:zlib";
import { describe, expect, it } from "vitest";
import { compressDir, listFiles, pruneDir, shouldCompress } from "../src/compress.ts";
import { makeDir, noise } from "./fixtures.ts";

describe("compressDir", () => {
  it("writes Brotli and gzip copies of text assets that decode to the file", async () => {
    const js = "export const a = 1;\n".repeat(500);
    const dir = makeDir({
      "assets/app-AAAAAAAA.js": js,
      "assets/app-BBBBBBBB.css": "body{margin:0}".repeat(200),
      "assets/small.js": "x",
      "icon.png": Buffer.alloc(5000),
      "fonts/a.woff2": Buffer.alloc(5000),
    });
    const done = await compressDir(dir);
    expect(done).toEqual(["assets/app-AAAAAAAA.js", "assets/app-BBBBBBBB.css"]);
    expect(brotliDecompressSync(readFileSync(join(dir, "assets/app-AAAAAAAA.js.br"))).toString()).toBe(js);
    expect(gunzipSync(readFileSync(join(dir, "assets/app-AAAAAAAA.js.gz"))).toString()).toBe(js);
    for (const skipped of ["assets/small.js.br", "icon.png.br", "fonts/a.woff2.br"]) expect(existsSync(join(dir, skipped))).toBe(false);
  });

  it("is idempotent: running it again doesn't compress the copies", async () => {
    const dir = makeDir({ "a.js": "let x = 1;\n".repeat(300) });
    await compressDir(dir);
    await compressDir(dir);
    expect(listFiles(dir)).toEqual(["a.js", "a.js.br", "a.js.gz"]);
  });

  it("skips a copy that would be larger than the file", async () => {
    const dir = makeDir({ "a.json": noise(2000) });
    await compressDir(dir);
    const raw = readFileSync(join(dir, "a.json")).length;
    for (const ext of [".br", ".gz"]) {
      const copy = join(dir, `a.json${ext}`);
      if (existsSync(copy)) expect(readFileSync(copy).length).toBeLessThan(raw);
    }
  });
});

describe("pruneDir", () => {
  it("deletes files that have a gzip copy and keeps everything else", async () => {
    const dir = makeDir({
      "index.html": "<html></html>",
      "assets/app-AAAAAAAA.js": "export const a = 1;\n".repeat(500),
      "assets/small.js": "x",
      "icon.png": Buffer.alloc(5000),
      "only-br.js": "y",
      "only-br.js.br": "copy",
    });
    await compressDir(dir);
    expect(pruneDir(dir)).toEqual(["assets/app-AAAAAAAA.js"]);
    expect(listFiles(dir)).toEqual([
      "assets/app-AAAAAAAA.js.br",
      "assets/app-AAAAAAAA.js.gz",
      "assets/small.js",
      "icon.png",
      "index.html",
      "only-br.js",
      "only-br.js.br",
    ]);
  });

  it("drops viewer-diagram.js's Brotli copy but keeps its gzip copy and other Brotli copies", async () => {
    const dir = makeDir({
      "viewer/viewer-diagram.js": "const mermaid = 1;\n".repeat(500),
      "assets/app-AAAAAAAA.js": "export const a = 1;\n".repeat(500),
    });
    await compressDir(dir);
    expect(pruneDir(dir)).toEqual(["assets/app-AAAAAAAA.js", "viewer/viewer-diagram.js", "viewer/viewer-diagram.js.br"]);
    expect(listFiles(dir)).toEqual(["assets/app-AAAAAAAA.js.br", "assets/app-AAAAAAAA.js.gz", "viewer/viewer-diagram.js.gz"]);
  });
});

describe("shouldCompress", () => {
  it.each([
    ["a.js", 2000, true],
    ["a.css", 2000, true],
    ["icon.svg", 2000, true],
    ["manifest.webmanifest", 2000, true],
    ["a.js", 100, false],
    ["a.png", 2000, false],
    ["a.woff2", 2000, false],
    ["a.js.br", 2000, false],
  ])("%s (%i bytes) → %s", (file, size, want) => expect(shouldCompress(file, size)).toBe(want));
});
