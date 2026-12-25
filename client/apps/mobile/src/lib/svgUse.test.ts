import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

// The app draws its own icons from fixed shapes. react-native-svg can also
// parse SVG text and its CSS (SvgXml, SvgCss, SvgUri and the /css entry);
// that parser must never get text from an agent, a sender or a server.
const SHAPES_ONLY = /^import Svg(, \{[A-Za-z, ]+\})? from "react-native-svg";$/;

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const path = join(dir, e.name);
    if (e.isDirectory()) return sources(path);
    return /\.tsx?$/.test(e.name) && !/\.test\.tsx?$/.test(e.name) ? [path] : [];
  });
}

describe("react-native-svg", () => {
  it("is used for fixed shapes only, never to parse SVG text", () => {
    const uses = sources(join(__dirname, "..")).flatMap((path) =>
      readFileSync(path, "utf8")
        .split("\n")
        .filter((line) => /["']react-native-svg/.test(line))
        .map((line) => ({ path, line })),
    );
    expect(uses.length).toBeGreaterThan(0);
    for (const use of uses) {
      expect(use.line, use.path).toMatch(SHAPES_ONLY);
      expect(use.line, use.path).not.toMatch(/SvgXml|SvgCss|SvgUri|SvgFromXml|SvgFromUri|SvgAst|parse/);
    }
  });
});
