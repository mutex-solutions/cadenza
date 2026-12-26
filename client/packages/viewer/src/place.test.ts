import { describe, expect, it } from "vitest";
import { renderPost } from "./viewer.ts";
import type { AttachmentView } from "./types.ts";

const slot = (name: string) => ({ name, block: "text", label: name, value: { md: name, html: `<p>${name}</p>` } });
const attachments = [
  { index: 0, template: "plan", version: 1, data: { template: "plan", version: 1, slots: [slot("goal"), slot('a"b'), slot("risks")] } },
  { index: 2, file: { sha256: "x", name: "notes.bin", type: "application/octet-stream", size: 1 } },
] as unknown as AttachmentView[];

function draw() {
  const box = document.createElement("div");
  return { box, viewer: renderPost(box, attachments, { resolveFile: () => Promise.resolve("") }) };
}

describe("the place after a part", () => {
  it("is right after the slot, and the same box every time", () => {
    const { box, viewer } = draw();
    const place = viewer.placeAfter(0, "goal");
    expect(place?.previousElementSibling?.getAttribute("data-slot")).toBe("goal");
    expect(place?.nextElementSibling?.getAttribute("data-slot")).toBe('a"b');
    expect(viewer.placeAfter(0, "goal")).toBe(place);
    expect(box.querySelectorAll(".cz-place")).toHaveLength(1);
  });

  it("takes any name an agent gave a slot", () => {
    expect(draw().viewer.placeAfter(0, 'a"b')?.previousElementSibling?.getAttribute("data-slot")).toBe('a"b');
  });

  it("is at the end of an attachment when no slot is named, also after one that is", () => {
    const { viewer } = draw();
    viewer.placeAfter(0, "goal");
    const end = viewer.placeAfter(0);
    expect(end?.nextElementSibling).toBeNull();
    expect(end?.previousElementSibling?.getAttribute("data-slot")).toBe("risks");
    expect(viewer.placeAfter(2)?.closest(".cz-attachment")?.getAttribute("data-index")).toBe("2");
  });

  it("is found when the parts lie in boxes of their own, as on pages", () => {
    const { box, viewer } = draw();
    const goal = box.querySelector('[data-slot="goal"]')!;
    const page = document.createElement("div");
    goal.replaceWith(page);
    page.append(goal);
    const place = viewer.placeAfter(0, "goal");
    expect(place?.parentElement).toBe(page);
    expect(viewer.placeAfter(0, "goal")).toBe(place);
  });

  it("puts questions before each HTML file but after other files, once", () => {
    const files = ["text/html", "text/html", "text/plain"].map((type, index) => ({
      index,
      file: { type, name: `file${index}`, sha256: "x", size: 1 },
    }));
    const viewer = renderPost(document.createElement("div"), files, { resolveFile: async () => "" });
    for (const index of [0, 1]) {
      const place = viewer.placeAfter(index)!;
      expect(place.nextElementSibling?.className).toBe("cz-webpage");
      expect(viewer.placeAfter(index)).toBe(place);
    }
    expect(viewer.placeAfter(2)?.nextElementSibling).toBeNull();
  });

  it("is null for a part the post doesn't have", () => {
    const { viewer } = draw();
    expect(viewer.placeAfter(1)).toBeNull();
    expect(viewer.placeAfter(0, "gone")).toBeNull();
  });
});
