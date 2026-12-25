import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { keepLine } from "./keep-line.ts";

const ROW = 20;
const HEIGHT = 200;
let resized: () => void;
let stopped = 0;

beforeEach(() => {
  stopped = 0;
  window.ResizeObserver = class {
    constructor(f: () => void) {
      resized = f;
    }
    observe() {}
    unobserve() {}
    disconnect() {
      stopped++;
    }
  } as unknown as typeof ResizeObserver;
});
afterEach(() => {
  vi.restoreAllMocks();
  delete (window as { ResizeObserver?: unknown }).ResizeObserver;
  delete (Range.prototype as { getBoundingClientRect?: unknown }).getBoundingClientRect;
});

/** A box 200 px high with rows of 20 px, whose text wraps after as many characters as the box is wide. */
function log(text: string) {
  const box = document.createElement("pre");
  box.textContent = text;
  document.body.append(box);
  let width = 40;
  let top = 0;
  const rowOf = (i: number) => {
    const lines = text.slice(0, i).split("\n");
    const whole = lines.slice(0, -1).reduce((n, l) => n + Math.max(1, Math.ceil(l.length / width)), 0);
    return whole + Math.floor(lines.at(-1)!.length / width);
  };
  const get = (name: string, value: () => number) => Object.defineProperty(box, name, { get: value, configurable: true });
  const most = () => Math.max(0, box.scrollHeight - HEIGHT);
  get("clientWidth", () => width);
  get("clientHeight", () => HEIGHT);
  get("scrollHeight", () => Math.max(HEIGHT, (rowOf(text.length - 1) + 1) * ROW));
  Object.defineProperty(box, "scrollTop", { get: () => top, set: (y: number) => void (top = Math.min(most(), Math.max(0, y))) });
  Range.prototype.getBoundingClientRect = function () {
    const y = rowOf(this.startOffset) * ROW - top;
    return { top: y, bottom: y + ROW } as DOMRect;
  };
  const stop = keepLine(box);
  return {
    box,
    stop,
    scroll(y: number) {
      box.scrollTop = y;
      box.dispatchEvent(new Event("scroll"));
    },
    /** The browser wraps the text anew, then tells of the width, then of the scrolling that came with it. */
    resize(w: number) {
      width = w;
      box.scrollTop = top;
      resized();
      box.dispatchEvent(new Event("scroll"));
    },
    /** The same when something measured the page first: the scrolling is told of before the width. */
    resizeMeasured(w: number) {
      width = w;
      box.scrollTop = top;
      box.dispatchEvent(new Event("scroll"));
      resized();
    },
    entry: () => Math.floor([...text].findIndex((c, i) => c !== "\n" && rowOf(i) * ROW >= top) / 101),
  };
}
// A hundred entries of 100 characters: three rows each at 40, one at 100.
const entries = Array.from({ length: 100 }, (_, i) => `${i} `.padEnd(100, "x")).join("\n");

describe("a log that gets another width", () => {
  it("keeps the entry you scrolled to, also after coming back", () => {
    const p = log(entries);
    p.scroll(50 * 3 * ROW);
    expect(p.entry()).toBe(50);
    p.resize(100);
    expect(p.entry()).toBe(50);
    p.resize(40);
    expect(p.box.scrollTop).toBe(50 * 3 * ROW);
  });

  it("keeps the entry when the shorter text first pushes the box to its end", () => {
    const p = log(entries);
    p.scroll(70 * 3 * ROW);
    p.resizeMeasured(100);
    expect(p.entry()).toBe(70);
    p.resizeMeasured(40);
    expect(p.entry()).toBe(70);
  });

  it("keeps the end at the end and the start at the start", () => {
    const p = log(entries);
    p.resize(100);
    expect(p.box.scrollTop).toBe(0);
    p.scroll(1e6);
    p.resize(40);
    expect(p.box.scrollTop).toBe(300 * ROW - HEIGHT);
  });

  it("comes back to the text after a width at which all of it showed", () => {
    const p = log("y".repeat(1000));
    p.scroll(5 * ROW);
    p.resize(500);
    expect(p.box.scrollTop).toBe(0);
    p.resize(40);
    expect(p.box.scrollTop).toBe(5 * ROW);
  });

  it("stops with the post", () => {
    const p = log(entries);
    p.stop();
    expect(stopped).toBe(1);
  });
});
