// @vitest-environment node
import { readdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { build } from "vite";
import { describe, expect, it } from "vitest";
import { woff2Only } from "../scripts/woff2-only.mjs";
import config from "../vite.config.ts";

const theme = fileURLToPath(new URL("../src/theme/", import.meta.url));

describe("woff2Only", () => {
  const drop = (value) => {
    const decl = { value };
    woff2Only().Declaration.src(decl);
    return decl.value;
  };

  it("drops the WOFF source next to a WOFF2 one", () => {
    expect(drop("url(./a.woff2) format('woff2'), url(./a.woff) format('woff')")).toBe("url(./a.woff2) format('woff2')");
  });

  it("keeps a font that only has WOFF", () => {
    expect(drop("local('A'), url(./a.woff) format('woff')")).toBe("local('A'), url(./a.woff) format('woff')");
  });

  it("leaves the app's build with WOFF2 fonts only", async () => {
    const styles = readdirSync(`${theme}styles`).filter((f) => f.endsWith(".css"));
    const { output } = await build({
      configFile: false,
      logLevel: "silent",
      css: config.css,
      build: {
        write: false,
        assetsInlineLimit: 0,
        rolldownOptions: { input: [`${theme}fonts.css`, ...styles.map((f) => `${theme}styles/${f}`)] },
      },
    });
    const css = output.filter((f) => f.fileName.endsWith(".css")).map((f) => String(f.source));
    expect(output.filter((f) => f.fileName.endsWith(".woff2")).length).toBeGreaterThan(0);
    expect(output.filter((f) => f.fileName.endsWith(".woff")).map((f) => f.fileName)).toEqual([]);
    expect(css.join("\n")).not.toContain(".woff)");
  });
});
