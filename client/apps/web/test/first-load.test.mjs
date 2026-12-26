// @vitest-environment node
import { fileURLToPath } from "node:url";
import { build } from "vite";
import { beforeAll, describe, expect, it } from "vitest";
import config from "../vite.config.ts";

describe("the first load", () => {
  let startup = [];
  let later = [];

  beforeAll(async () => {
    const { plugins, css, build: options } = config;
    const root = fileURLToPath(new URL("..", import.meta.url));
    const { output } = await build({ configFile: false, logLevel: "silent", root, plugins, css, build: { ...options, write: false } });
    const html = String(output.find((f) => f.fileName === "index.html").source);
    startup = output.filter((f) => f.type === "chunk" && html.includes(f.fileName));
    later = output.filter((f) => f.type === "chunk" && !startup.includes(f));
  }, 120_000);

  it("has the app's code in one file", () => {
    const own = startup.filter((c) => Object.keys(c.modules).some((id) => id.startsWith("/")));
    expect(own.map((c) => c.name)).toHaveLength(1);
  });

  it("leaves out the licences, which have a chunk of their own", () => {
    const has = (c) => c.code.includes("Third-party software and fonts in Cadenza");
    expect(startup.filter(has)).toEqual([]);
    expect(later.filter(has).map((c) => c.name)).toEqual(["LicencesPage"]);
  });

  it("leaves out the colours and fonts of every style, which the stylesheet has", () => {
    const used = startup.flatMap((c) => Object.entries(c.modules).filter(([, m]) => m.renderedLength > 0));
    const tokens = used.map(([id]) => id.split("/tokens/src/")[1]).filter(Boolean);
    expect(tokens).toContain("ids.ts");
    for (const table of ["schemes.ts", "styles.ts", "fonts.ts", "fallbacks.ts"]) expect(tokens).not.toContain(table);
  });
});
