import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { measureDist, pageFiles, stableKey, withoutHashedRefs } from "../src/measure.ts";
import { indexHtml, makeDir, noise } from "./fixtures.ts";

describe("stableKey", () => {
  it.each([
    ["assets/index-mO1Uzzv2.js", "assets/index.js"],
    ["assets/elk-QONTBCTQ-D8yPnNCd.js", "assets/elk-QONTBCTQ.js"],
    ["assets/index-Cs5of7Dp.css", "assets/index.css"],
    ["assets/chunk-a_b-cdef.js", "assets/chunk.js"],
    ["viewer/viewer-diagram.js", "viewer/viewer-diagram.js"],
    ["sw.js", "sw.js"],
  ])("%s → %s", (file, key) => expect(stableKey(file)).toBe(key));
});

describe("withoutHashedRefs", () => {
  it("replaces the hashes in the names a file refers to, keeping its length", () => {
    const src = Buffer.from(`import"./chunk-HAGFOTED-BZj0XKmM.js";url(./a-Cs5of7Dp.css);"./x-AbCd_-12.mjs"`);
    const out = withoutHashedRefs(src);
    expect(out.toString()).toBe(`import"./chunk-HAGFOTED-00000000.js";url(./a-00000000.css);"./x-00000000.mjs"`);
    expect(out.length).toBe(src.length);
  });

  it("returns the same buffer when there is nothing to replace", () => {
    const src = Buffer.from("console.log(1)");
    expect(withoutHashedRefs(src)).toBe(src);
  });
});

describe("pageFiles", () => {
  it("finds scripts, module preloads, stylesheets and preloaded fonts in any attribute order", () => {
    const html = `<script type="module" crossorigin src="/assets/index-a.js"></script>
      <link rel="modulepreload" crossorigin href="/assets/react-b.js">
      <link href="/assets/x-c.js" rel="modulepreload">
      <link rel="stylesheet" crossorigin href="/assets/index-d.css">
      <link rel="preload" as="font" href="/fonts/inter.woff2" crossorigin>
      <link rel="preload" as="image" href="/hero.png">
      <link rel="manifest" href="/manifest.webmanifest">`;
    expect(pageFiles(html)).toEqual({
      scripts: ["assets/index-a.js", "assets/react-b.js", "assets/x-c.js"],
      styles: ["assets/index-d.css"],
      fonts: ["fonts/inter.woff2"],
    });
  });
});

describe("measureDist", () => {
  it("groups files by when they load and measures them compressed", async () => {
    const dist = makeDir({
      "index.html": indexHtml(["assets/index-AAAAAAAA.js"], ["assets/index-BBBBBBBB.css"]),
      "assets/index-AAAAAAAA.js": "console.log(1);".repeat(2000),
      "assets/index-BBBBBBBB.css": "a{color:red}".repeat(100),
      "assets/Thread-CCCCCCCC.js": noise(20_000),
      "viewer/viewer.js": "x".repeat(5000),
      "fonts/inter-DDDDDDDD.woff2": Buffer.alloc(3000, 7),
      "icon.png": Buffer.alloc(100),
    });
    const m = await measureDist(dist);
    const by = Object.fromEntries(m.files.map((f) => [f.key, f]));
    expect(Object.keys(by).sort()).toEqual([
      "assets/Thread.js",
      "assets/index.css",
      "assets/index.js",
      "fonts/inter-DDDDDDDD.woff2",
      "viewer/viewer.js",
    ]);
    expect(by["assets/index.js"]?.group).toBe("initial");
    expect(by["assets/index.css"]?.group).toBe("initial");
    expect(by["assets/Thread.js"]?.group).toBe("chunk");
    expect(by["viewer/viewer.js"]?.group).toBe("viewer");
    expect(by["fonts/inter-DDDDDDDD.woff2"]).toMatchObject({ group: "font", raw: 3000, brotli: 3000, gzip: 3000 });
    const index = by["assets/index.js"];
    expect(index?.brotli).toBeLessThan(index?.gzip ?? 0);
    expect(index?.gzip).toBeLessThan(index?.raw ?? 0);
    expect(m.pages["index.html"]).toEqual({ scripts: ["assets/index.js"], styles: ["assets/index.css"], fonts: [] });
  });

  it("uses the build's compressed copies when they exist", async () => {
    const dist = makeDir({ "index.html": indexHtml(["assets/a-AAAAAAAA.js"]), "assets/a-AAAAAAAA.js": noise(4000) });
    writeFileSync(join(dist, "assets/a-AAAAAAAA.js.br"), Buffer.alloc(123));
    writeFileSync(join(dist, "assets/a-AAAAAAAA.js.gz"), Buffer.alloc(456));
    const [file] = (await measureDist(dist)).files;
    expect(file).toMatchObject({ brotli: 123, gzip: 456 });
  });

  it("measures a chunk the same whatever the hashes of the chunks it imports", async () => {
    const body = noise(20_000);
    const chunk = (h1: string, h2: string) => `import{a}from"./dep-${h1}.js";import"./style-${h2}.css";${body}`;
    const one = makeDir({ "index.html": "", "assets/big-AAAAAAAA.js": chunk("D8yPnNCd", "Cs5of7Dp") });
    const two = makeDir({ "index.html": "", "assets/big-AAAAAAAA.js": chunk("BAa9Okkm", "x_Z-1234") });
    writeFileSync(join(two, "assets/big-AAAAAAAA.js.br"), Buffer.alloc(1));
    const [a] = (await measureDist(one)).files;
    const [b] = (await measureDist(two)).files;
    expect(b?.brotli).toBe(a?.brotli);
    expect(b?.gzip).toBe(a?.gzip);
    expect(a?.brotli).toBeGreaterThan(1);
  });

  it("never reports a compressed size above the file's own", async () => {
    const dist = makeDir({ "index.html": "", "assets/a-AAAAAAAA.js": "x" });
    const [file] = (await measureDist(dist)).files;
    expect(file).toMatchObject({ raw: 1, brotli: 1, gzip: 1 });
  });

  it("keeps keys distinct when two files differ only by hash", async () => {
    const dist = makeDir({ "index.html": "", "assets/a-AAAAAAAA.js": "1", "assets/a-BBBBBBBB.js": "2" });
    const keys = (await measureDist(dist)).files.map((f) => f.key);
    expect(keys).toEqual(["assets/a.js", "assets/a.js~2"]);
  });

  it("reads public pages that exist and skips those that don't", async () => {
    const dist = makeDir({ "index.html": "", "p.html": indexHtml(["assets/p-AAAAAAAA.js"]), "assets/p-AAAAAAAA.js": "1" });
    const m = await measureDist(dist, ["index.html", "p.html", "s.html"]);
    expect(Object.keys(m.pages)).toEqual(["index.html", "p.html"]);
    expect(m.pages["p.html"]?.scripts).toEqual(["assets/p.js"]);
  });
});
