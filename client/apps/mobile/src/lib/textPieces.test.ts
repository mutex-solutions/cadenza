import { describe, expect, it } from "vitest";
import { textPieces } from "./textPieces";

describe("textPieces", () => {
  it("cuts a long text into pieces of 40 lines and loses nothing", () => {
    const text = Array.from({ length: 95 }, (_, i) => (i % 3 ? `line ${i}` : "")).join("\n") + "\n";
    const pieces = textPieces(text);
    expect(pieces.map((p) => p.split("\n").length)).toEqual([40, 40, 16]);
    expect(pieces.join("\n")).toBe(text);
  });
});
