import { afterEach, describe, expect, it, vi } from "vitest";
import { loadReadingFont } from "./readingFont.ts";

const root = document.documentElement;

afterEach(() => {
  root.style.removeProperty("--prose");
  Reflect.deleteProperty(document, "fonts");
});

describe("the reading font", () => {
  it("is asked for as the look names it", () => {
    const load = vi.fn(() => Promise.resolve([]));
    Object.defineProperty(document, "fonts", { value: { load }, configurable: true });
    root.style.setProperty("--prose", '"Geist Variable", sans-serif');
    loadReadingFont();
    expect(load).toHaveBeenCalledWith('1em "Geist Variable", sans-serif');
  });

  it("does nothing where the browser has no font loading", () => {
    root.style.setProperty("--prose", "serif");
    expect(loadReadingFont).not.toThrow();
  });
});
