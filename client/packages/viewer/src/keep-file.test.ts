import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { PLACE_EVENT } from "@cadenza/app-state";
import { renderPost } from "./core.ts";
import { ref } from "./test/fixtures.ts";
import { options } from "./test/setup.ts";

let resized: (() => void)[] = [];
let stopped = 0;

beforeEach(() => {
  resized = [];
  stopped = 0;
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(f: () => void) {
        resized.push(f);
      }
      observe() {}
      disconnect() {
        stopped++;
      }
    },
  );
  window.ResizeObserver = globalThis.ResizeObserver;
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

/** Three files, laid out by hand: one under the other from 720 px, else side by side with the track scrolled to the first. */
function post(start = 0) {
  const el = document.createElement("div");
  document.body.append(el);
  const files = ["a", "b", "c"].map((n, index) => ({ index, file: ref(`./${n}.zip`, "application/zip") }));
  const viewer = renderPost(el, files, options());
  const track = el.querySelector<HTMLElement>(".cz-track")!;
  const sections = [...el.querySelectorAll<HTMLElement>(".cz-attachment")];
  let width = 0;
  let pageY = 0;
  const stacked = () => width >= 720;
  vi.spyOn(document.documentElement, "scrollHeight", "get").mockReturnValue(9000);
  const at = (o: object, name: string, get: () => number) => Object.defineProperty(o, name, { get, configurable: true });
  at(track, "clientWidth", () => width);
  at(track, "scrollWidth", () => (stacked() ? width : 3 * width + 32));
  sections.forEach((s, i) => {
    at(s, "offsetTop", () => (stacked() ? i * 1000 : 0));
    at(s, "offsetLeft", () => (stacked() ? 0 : i * (width + 16)));
    const box = () => ({ top: start + (stacked() ? i * 1000 : 0) - pageY, height: 1000 }) as DOMRect;
    s.getBoundingClientRect = box;
    (s.firstElementChild as HTMLElement).getBoundingClientRect = box;
  });
  vi.spyOn(window, "scrollY", "get").mockImplementation(() => pageY);
  const scrollBy = (o: ScrollToOptions) => {
    pageY = Math.min(pageY + o.top!, document.documentElement.scrollHeight - window.innerHeight);
  };
  vi.spyOn(window, "scrollBy").mockImplementation(scrollBy as typeof window.scrollBy);
  return {
    viewer,
    track,
    top: (i: number) => sections[i]!.getBoundingClientRect().top,
    pageY: () => pageY,
    /** Another width, not yet told to the post. */
    layOut: (w: number) => (width = w),
    counter: () => el.querySelector(".cz-counter")!.textContent,
    resize(w: number) {
      width = w;
      track.scrollLeft = 0;
      for (const f of resized) f();
    },
    scrollPage(y: number) {
      pageY = y;
      document.dispatchEvent(new Event("scroll"));
    },
  };
}

describe("a post with several files that gets another width", () => {
  it("goes back to the file you were on, also after the files stood one under the other", () => {
    const p = post();
    p.resize(664);
    p.viewer.show(2);
    p.resize(900);
    p.resize(664);
    expect(p.counter()).toBe("3 / 3");
    expect(p.track.scrollLeft).toBe(2 * 680);
  });

  it("follows the file you read while they stand one under the other", () => {
    const p = post();
    p.resize(900);
    p.scrollPage(1100);
    p.resize(664);
    expect(p.counter()).toBe("2 / 3");
    expect(p.track.scrollLeft).toBe(680);
    p.scrollPage(0);
    expect(p.counter()).toBe("2 / 3");
  });

  it("keeps the file you chose at its height when the files come to stand one under the other, and back", () => {
    const p = post();
    p.resize(664);
    p.scrollPage(200);
    p.viewer.show(1);
    p.track.scrollLeft = 680;
    p.track.dispatchEvent(new Event("scroll"));
    p.resize(900);
    expect(p.top(1)).toBe(-200);
    expect(p.counter()).toBe("2 / 3");
    p.resize(664);
    expect(p.top(1)).toBe(-200);
  });

  it("keeps the file you were on when the browser moves the strip itself in a narrower window, and follows the next swipe", () => {
    const p = post();
    p.resize(900);
    p.scrollPage(1100);
    expect(p.counter()).toBe("2 / 3");
    // Safari snaps to the last file, and says so before anything else tells of the new width.
    p.layOut(664);
    p.track.scrollLeft = 2 * 680;
    p.track.dispatchEvent(new Event("scroll"));
    expect(p.counter()).toBe("2 / 3");
    expect(p.track.scrollLeft).toBe(680);
    p.track.scrollLeft = 2 * 680;
    p.track.dispatchEvent(new Event("scroll"));
    expect(p.counter()).toBe("3 / 3");
  });

  it.each([0, 229])("keeps a file starting at %i when the window widens before the scroll event", (start) => {
    vi.spyOn(window, "innerHeight", "get").mockReturnValue(600);
    const p = post(start);
    p.resize(664);
    p.viewer.show(1);
    p.track.scrollLeft = 680;
    p.track.dispatchEvent(new Event("scroll"));
    window.scrollBy({ top: 250 });
    const before = p.top(1);
    p.layOut(900);
    document.dispatchEvent(new Event("scroll"));
    expect(p.top(1)).toBe(before);
    expect(p.counter()).toBe("2 / 3");
  });

  it.each([false, true])("finishes a scroll limited by a late preview unless you moved on (moved: %s)", (moved) => {
    const p = post();
    p.resize(664);
    p.viewer.show(1);
    p.scrollPage(200);
    const height = vi.spyOn(document.documentElement, "scrollHeight", "get");
    height.mockReturnValue(window.innerHeight + 900);
    p.resize(900);
    expect(p.pageY()).toBe(900);
    document.dispatchEvent(new Event("scroll"));
    if (moved) p.scrollPage(500);
    height.mockReturnValue(9000);
    for (const f of resized) f();
    expect(p.pageY()).toBe(moved ? 500 : 1200);
  });

  it("keeps the chosen file when the browser anchors the next file as a preview arrives", () => {
    const p = post();
    p.resize(664);
    p.viewer.show(1);
    p.scrollPage(200);
    const file = p.track.children[1]!;
    const box = file.getBoundingClientRect;
    let height = 250;
    file.getBoundingClientRect = () => new DOMRect(0, box().top, 900, height);
    p.resize(900);
    expect(p.top(1)).toBe(-200);
    height += 488;
    vi.spyOn(document.documentElement, "scrollHeight", "get").mockReturnValue(9000 + 488);
    p.scrollPage(1200 + 488);
    for (const f of resized) f();
    expect(p.top(1)).toBe(-200);
    expect(p.counter()).toBe("2 / 3");
  });

  it("stays at the top of the page with the first file", () => {
    const p = post();
    p.resize(664);
    p.resize(900);
    expect(window.scrollBy).not.toHaveBeenCalled();
  });

  it("doesn't move the page when whoever changed the width put it back", () => {
    const p = post();
    p.resize(664);
    p.viewer.show(1);
    p.scrollPage(200);
    document.dispatchEvent(new Event(PLACE_EVENT));
    p.layOut(900);
    document.dispatchEvent(new Event(PLACE_EVENT));
    for (const f of resized) f();
    expect(p.pageY()).toBe(200);
  });

  it("knows the file you read when the width changes before the browser reports the scroll", () => {
    const p = post();
    p.resize(900);
    window.scrollBy({ top: 2100 });
    document.dispatchEvent(new Event(PLACE_EVENT));
    p.layOut(664);
    document.dispatchEvent(new Event(PLACE_EVENT));
    expect(p.counter()).toBe("3 / 3");
  });

  it("leaves a swipe alone when only the height changes", () => {
    const p = post();
    p.resize(664);
    p.track.scrollLeft = 300;
    for (const f of resized) f();
    expect(p.track.scrollLeft).toBe(300);
  });

  it("no longer counts for a post that is gone", () => {
    const p = post();
    p.resize(664);
    const counter = p.viewer.element.querySelector(".cz-counter")!;
    p.viewer.destroy();
    p.track.scrollLeft = 680;
    p.track.dispatchEvent(new Event("scroll"));
    expect(counter.textContent).toBe("1 / 3");
  });

  it("stops with the post", () => {
    const p = post();
    p.resize(900);
    const watching = resized.length;
    expect(watching).toBe(3); // the file you are on, whether the row scrolls, and how tall the strip is
    p.viewer.destroy();
    expect(stopped).toBe(watching);
    p.scrollPage(1100);
    expect(resized).toHaveLength(watching);
  });
});
