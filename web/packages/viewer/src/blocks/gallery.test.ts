import { describe, expect, it } from "vitest";
import { ref } from "../test/fixtures.ts";
import { ctx } from "../test/setup.ts";
import { gallery } from "./gallery.ts";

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
});
