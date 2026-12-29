import { describe, expect, it } from "vitest";

declare global {
  interface ImportMeta {
    glob(patterns: string[], options: { query: "?raw"; import: "default"; eager: true }): Record<string, string>;
  }
}

// What a screen reader needs from every screen, also from the next one: read from the source, as Vitest reads it.
const FILES = import.meta.glob(["../**/*.tsx", "!../**/*.test.tsx", "!../test/**"], { query: "?raw", import: "default", eager: true });

/** The files with a piece of code in them, by path. */
const having = (what: RegExp) =>
  Object.entries(FILES)
    .filter(([, text]) => what.test(text))
    .map(([path]) => path);

describe("every screen, read by a screen reader", () => {
  it("opens what lies over the app with SheetModal, which the escape gesture closes", () => {
    expect(having(/import \{[^}]*\bModal\b[^}]*\} from "react-native"/)).toEqual(["./SheetModal.tsx"]);
  });
  it("names a menu's row and a tab through readRole, as an iPhone has no word for them", () => {
    expect(having(/readRole\("tab"\)/)).toContain("./Segmented.tsx");
    expect(having(/accessibilityRole="(menuitem|tab)"/)).toEqual([]);
  });
  it("shows an error in a line that is announced", () => {
    const error = (line: string) => new RegExp(`<${line}\\b[^>]*colors\\.danger[^>]*>\\s*\\{[\\w.]*error\\}`, "i");
    expect(having(error("LiveText"))).toContain("../features/artifact/ReviewCard.tsx");
    expect(having(error("Text"))).toEqual([]);
  });
});
