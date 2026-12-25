import { afterEach, describe, expect, it, vi } from "vitest";
import { barBottom, nameVersion, placeQuery, postInAddress, watchBars } from "./pagesHost.ts";

const here = () => location.pathname + location.search;

describe("the address of a version with pages", () => {
  it("gives Copy link the version and page, and names the version that comes on screen", () => {
    history.replaceState({ depth: 2 }, "", "/a/t_1?do=share&post=p_2&page=plan&part=checks");
    expect(postInAddress(location.search)).toBe("p_2");
    expect(placeQuery()).toBe("?post=p_2&page=plan&part=checks");
    nameVersion({ id: "p_2", paged: true }, "p_3");
    expect(placeQuery()).toBe("?post=p_2&page=plan&part=checks");
    nameVersion({ id: "p_1", paged: true }, "p_3");
    expect(here()).toBe("/a/t_1?do=share&post=p_1");
    nameVersion({ id: "p_3", paged: true }, "p_3");
    expect(here()).toBe("/a/t_1?do=share");
    expect(history.state).toEqual({ depth: 2 });
    nameVersion({ id: "p_1", paged: false }, "p_3");
    expect(here()).toBe("/a/t_1?do=share");
    expect(placeQuery()).toBe("");
    history.replaceState(null, "", "/");
  });
});

describe("the app's own bars", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    document.body.innerHTML = "";
  });

  it("tells of every change, also of a header that takes the place of another, until it is stopped", () => {
    const seen = new Set<Element>();
    let resized = () => {};
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(f: () => void) {
          resized = f;
        }
        observe = (el: Element) => void seen.add(el);
        unobserve = (el: Element) => void seen.delete(el);
        disconnect = () => seen.clear();
      },
    );
    const bar = (className: string, height: number, top: string) => {
      const el = document.createElement("div");
      el.className = className;
      el.style.top = top;
      el.getBoundingClientRect = () => new DOMRect(0, 0, 0, height);
      document.body.append(el);
      return el;
    };
    const wide = bar("page-h", 48, "0px");
    const questions = bar("cz-qtop", 44, "52px");
    const changed = vi.fn();
    const stop = watchBars(changed);
    expect(barBottom()).toBe(96);
    questions.getBoundingClientRect = () => new DOMRect(0, 0, 0, 0);
    resized();
    expect(changed).toHaveBeenCalledOnce();
    expect(barBottom()).toBe(48);
    wide.remove();
    const narrow = bar("back-bar", 50, "0px");
    resized();
    expect([...seen]).toEqual([questions, narrow]);
    stop();
    expect(seen.size).toBe(0);
  });
});
