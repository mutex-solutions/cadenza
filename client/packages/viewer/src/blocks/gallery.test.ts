import { afterEach, describe, expect, it, vi } from "vitest";
import { ref } from "../test/fixtures.ts";
import { ctx } from "../test/setup.ts";
import { gallery } from "./gallery.ts";

afterEach(() => void vi.unstubAllGlobals());

describe("gallery", () => {
  it("numbers items, captions them and names uncaptioned images after the slot", () => {
    const el = gallery(ctx(), {
      name: "g",
      block: "gallery",
      label: "Shots",
      value: [{ file: ref("a.png", "image/png"), caption: "First" }, { file: ref("b.png", "image/png") }, {}],
    });
    const items = el.querySelectorAll("figure");
    expect([...items].map((f) => f.dataset.item)).toEqual(["1", "2", "3"]);
    expect(items[0]?.querySelector("figcaption")?.textContent).toBe("First");
    expect(items[1]?.querySelector("img")?.getAttribute("alt")).toBe("Shots 2");
    expect(items[2]?.querySelector("img")).toBeNull();
  });

  it("reads what a picture shows before its caption", () => {
    const value = [{ file: ref("a.png", "image/png"), alt: "The total above one form", caption: "After" }];
    const el = gallery(ctx(), { name: "g", block: "gallery", label: "Shots", value });
    expect(el.querySelector("img")?.getAttribute("alt")).toBe("The total above one form");
    expect(el.querySelector("figcaption")?.textContent).toBe("After");
  });

  it("has a Tab stop with a name, so the arrows can scroll it", () => {
    vi.stubGlobal("ResizeObserver", undefined); // without it the box counts as one that scrolls
    const el = gallery(ctx(), { name: "g", block: "gallery", label: "Shots", value: [{ caption: "One" }, { caption: "Two" }] });
    expect(el.tabIndex).toBe(0);
    expect(el.getAttribute("aria-label")).toBe("Shots");
  });

  it("names a picture of an added gallery after the block, not by the server's key", () => {
    const value = [{ file: { sha256: "a", size: 1, type: "image/webp", name: "a.webp" } }];
    const el = gallery(ctx(), { name: "added_1", block: "gallery", label: "", value });
    expect(el.querySelector("img")?.alt).toBe("Pictures 1");
  });
});
