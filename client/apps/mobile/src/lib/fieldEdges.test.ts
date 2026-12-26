// The edge of a field is all that says where to write: the faint line of a card is not enough for it (WCAG 1.4.11).
import { describe, expect, it } from "vitest";

const FILES = import.meta.glob(["../**/*.tsx", "!../**/*.test.tsx", "!../test/**"], {
  query: "?raw",
  import: "default",
  eager: true,
});

describe("fields", () => {
  it("have an edge you can see", () => {
    const fields = Object.entries(FILES).flatMap(([path, text]) => [...text.matchAll(/<TextInput\b[\s\S]*?\/>/g)].map((m) => [path, m[0]]));
    expect(fields.length).toBeGreaterThan(4);
    const faint = fields.filter(([, field]) => /border\w*Color: [^,}]*colors\.(line|lineStrong)\b/.test(field ?? ""));
    expect(
      faint.map(([path]) => path),
      "use colors.muted",
    ).toEqual([]);
  });
});
