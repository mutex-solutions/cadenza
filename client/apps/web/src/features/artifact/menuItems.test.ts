import { describe, expect, it, vi } from "vitest";
import { artifactMenu, type MenuActions } from "./menuItems.ts";

const actions: MenuActions = {
  open: vi.fn(),
  edit: vi.fn(),
  copyId: vi.fn(),
  copyLink: vi.fn(),
  togglePublished: vi.fn(),
  toggleStar: vi.fn(),
  toggleArchived: vi.fn(),
};

describe("the artifact menu's letters", () => {
  it("gives Save a copy its own letter, not the page's Versions key", () => {
    const menu = artifactMenu({ own: false, id: "t1", elsewhere: true }, actions);
    const save = menu.find((m) => m.label === "Save a copy");
    expect(save?.hint).toBe("p");
    save?.onSelect();
    expect(actions.open).toHaveBeenCalledWith("save-copy");
  });
  it("offers Comment on your canvas only for a version an agent made", () => {
    const labels = (byAgent: boolean) => artifactMenu({ own: true, id: "t1", kind: "canvas", byAgent }, actions).map((m) => m.label);
    expect([labels(true).includes("Comment"), labels(false).includes("Comment")]).toEqual([true, false]);
  });
  it("never shows one letter beside two items", () => {
    for (const own of [true, false]) {
      const menu = artifactMenu({ own, id: "t1", kind: "canvas", elsewhere: !own, archivable: own }, actions);
      const letters = menu.flatMap((m) => (m.hint ? [m.hint] : []));
      expect(new Set(letters).size).toBe(letters.length);
      expect(letters).not.toContain("v");
    }
  });
});
