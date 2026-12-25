import { afterEach, describe, expect, it, vi } from "vitest";
import { setLook } from "./look.ts";
import { loadReadingFont } from "./readingFont.ts";

const css = vi.hoisted(() => {
  let arrive = () => {};
  const arrived = new Promise<void>((done) => (arrive = done));
  return { arrive, arrived };
});
vi.mock("./styles/graphite.css", async () => {
  await css.arrived;
  return {};
});

const root = document.documentElement;

afterEach(() => {
  setLook({ style: "terminal" });
  root.style.removeProperty("--prose");
  Reflect.deleteProperty(document, "fonts");
});

describe("the reading font", () => {
  it("is asked for as the look names it", async () => {
    const load = vi.fn(() => Promise.resolve([]));
    Object.defineProperty(document, "fonts", { value: { load }, configurable: true });
    root.style.setProperty("--prose", '"Geist Variable", sans-serif');
    await loadReadingFont();
    expect(load).toHaveBeenCalledWith('1em "Geist Variable", sans-serif');
  });

  it("waits for the stylesheet of the style, which brings the font", async () => {
    const load = vi.fn(() => Promise.resolve([]));
    Object.defineProperty(document, "fonts", { value: { load }, configurable: true });
    root.style.setProperty("--prose", '"Atkinson Hyperlegible Next Variable", sans-serif');
    setLook({ style: "graphite" });
    const asked = loadReadingFont();
    await new Promise((r) => setTimeout(r));
    expect(load).not.toHaveBeenCalled();
    css.arrive();
    await asked;
    expect(load).toHaveBeenCalledOnce();
  });

  it("does nothing where the browser has no font loading", async () => {
    root.style.setProperty("--prose", "serif");
    await expect(loadReadingFont()).resolves.toBeUndefined();
  });
});
