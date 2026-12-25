import { describe, expect, it } from "vitest";

declare global {
  interface ImportMeta {
    glob(patterns: string[], options: { query: "?raw"; import: "default"; eager: true }): Record<string, string>;
  }
}

// The app draws its own icons from fixed shapes. react-native-svg can also
// parse SVG text and its CSS (SvgXml, SvgCss, SvgUri and the /css entry);
// that parser must never get text from an agent, a sender or a server. Each shape is imported by itself, so the
// parser and the shapes the app doesn't draw are not in the app's code at all.
const SHAPES_ONLY =
  /^(import type \{[A-Za-z, ]+\} from "react-native-svg";|export const [A-Za-z]+ = require\("react-native-svg\/src\/elements\/[A-Za-z]+"\)\.default as typeof [A-Za-z]+;)$/;

// Vitest reads every source file (not tests) as text.
const FILES = import.meta.glob(["../**/*.ts", "../**/*.tsx", "!../**/*.test.ts", "!../**/*.test.tsx"], {
  query: "?raw",
  import: "default",
  eager: true,
});

describe("react-native-svg", () => {
  it("is used for fixed shapes only, never to parse SVG text", () => {
    const uses = Object.entries(FILES).flatMap(([path, text]) =>
      text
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
