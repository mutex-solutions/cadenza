import { afterEach, describe, expect, it, vi } from "vitest";
import { keepPlace } from "./keepPlace.ts";

type Box = [top: number, height: number, left?: number, width?: number];

/** A column whose pieces sit where `boxes` says; the window is 900 high, so the reading line is at 300. */
function column(boxes: Record<string, Box>): HTMLElement {
  document.body.innerHTML = `<div id="col"><h1 id="title"></h1><div class="cz-track" id="track"><div class="cz-attachment"><p id="one"></p></div><div class="cz-attachment"><p id="two"></p></div></div></div>`;
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
    const [top, height, left = 0, width = 600] = boxes[this.id] ?? [0, 0];
    return { top, height, left, right: left + width, bottom: top + height } as DOMRect;
  });
  vi.spyOn(window, "innerHeight", "get").mockReturnValue(900);
  vi.spyOn(document.documentElement, "scrollHeight", "get").mockReturnValue(5000);
  return document.getElementById("col")!;
}
const scrolled = (y: number) => vi.spyOn(window, "scrollY", "get").mockReturnValue(y);

afterEach(() => vi.restoreAllMocks());

describe("keeping your place", () => {
  it("scrolls by what the piece you were reading moved, at the same part of it", () => {
    const boxes: Record<string, Box> = { col: [-500, 3000], title: [-500, 50], one: [-400, 500], two: [200, 400] };
    const by = vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    scrolled(500);
    // A quarter into the second piece; it ends up higher and half as tall.
    keepPlace(column(boxes), () => Object.assign(boxes, { two: [100, 200] }));
    expect(by).toHaveBeenCalledWith({ top: 100 + 50 - 300, behavior: "instant" });
  });

  it("goes by the file on screen, not the one beside it", () => {
    const boxes: Record<string, Box> = { col: [-500, 3000], title: [-500, 50], one: [100, 400], two: [100, 400, 616] };
    const by = vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    scrolled(500);
    keepPlace(column(boxes), () => Object.assign(boxes, { one: [100, 400], two: [520, 400] }));
    expect(by).toHaveBeenCalledWith({ top: 0, behavior: "instant" });
  });

  it("doesn't go by a file whose edge lies under the column's padding", () => {
    const boxes: Record<string, Box> = { col: [0, 900, -20, 640], title: [0, 50], one: [100, 400], two: [100, 400, 616] };
    const by = vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    scrolled(0);
    keepPlace(column(boxes), () => Object.assign(boxes, { two: [520, 400] }));
    expect(by).not.toHaveBeenCalled();
  });

  it.each([0, -1])("keeps a later file at the top of the page too (left: %i)", (left) => {
    const boxes: Record<string, Box> = { col: [0, 900], title: [0, 50], one: [100, 400, -616], two: [100, 400, left] };
    const by = vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    scrolled(0);
    keepPlace(column(boxes), () => Object.assign(boxes, { one: [100, 400], two: [520, 400] }));
    expect(by).toHaveBeenCalledWith({ top: 420, behavior: "instant" });
  });

  it("stays at the top of the page", () => {
    const by = vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    scrolled(0);
    const change = vi.fn();
    keepPlace(column({ col: [0, 3000], title: [60, 50] }), change);
    expect(change).toHaveBeenCalledTimes(1);
    expect(by).not.toHaveBeenCalled();
  });
});
