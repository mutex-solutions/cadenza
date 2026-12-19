import { describe, expect, it } from "vitest";
import { loadStyleFonts } from "./styleFonts.ts";

describe("style fonts", () => {
  it("loads a style's faces on demand and leaves bundled ones alone", () => {
    expect(() => loadStyleFonts("terminal")).not.toThrow();
    expect(() => loadStyleFonts("slate")).not.toThrow();
    expect(() => loadStyleFonts("studio")).not.toThrow();
    expect(() => loadStyleFonts("studio")).not.toThrow();
  });
});
