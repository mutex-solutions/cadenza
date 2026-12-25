import { describe, expect, it } from "vitest";
import { preloadFont } from "../scripts/preload-font.mjs";

const run = (files) =>
  preloadFont().transformIndexHtml.handler("", { bundle: Object.fromEntries(files.map((f) => [f, { type: "asset" }])) });

describe("preload-font", () => {
  it("preloads the default main font, and only that one", () => {
    const tags = run(["assets/geist-latin-wght-normal-AAAAAAAA.woff2", "assets/geist-mono-latin-wght-normal-XN7g48iV.woff2"]);
    expect(tags).toEqual([
      {
        tag: "link",
        attrs: {
          rel: "preload",
          as: "font",
          type: "font/woff2",
          crossorigin: true,
          href: "/assets/geist-mono-latin-wght-normal-XN7g48iV.woff2",
        },
        injectTo: "head",
      },
    ]);
  });

  it("fails the build when the font is gone, instead of quietly not preloading", () => {
    expect(() => run(["assets/geist-latin-wght-normal-AAAAAAAA.woff2"])).toThrow(/no Geist Mono file/);
  });
});
