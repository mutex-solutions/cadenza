import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { pagesInAddress } from "./address.ts";
import type { PageMove } from "./types.ts";

const move = (m: Partial<PageMove>): PageMove => ({
  page: "start",
  title: "",
  index: 0,
  count: 3,
  contents: false,
  depth: 0,
  how: "replace",
  ...m,
});

/** A viewer that records what the host asks of it. */
function fakeViewer(depth: { n: number }) {
  return {
    openPage: vi.fn(() => true),
    pageBack: vi.fn(() => {
      if (depth.n <= 0) return false;
      depth.n--;
      return true;
    }),
    pressPage: vi.fn(),
  };
}

const here = () => location.pathname + location.search + location.hash;
const pop = (state: unknown, url: string) => {
  history.replaceState(state, "", url);
  window.dispatchEvent(new PopStateEvent("popstate", { state }));
};

let stop = () => {};
beforeEach(() => history.replaceState({ depth: 2, from: "/" }, "", "/a/t_1"));
afterEach(() => stop());

describe("the address of a paged post", () => {
  it("opens on the place the address names, only for the version it names", () => {
    history.replaceState(null, "", "/a/t_1?post=p_2&page=plan&part=checks");
    const mine = pagesInAddress({ post: "p_2", first: "start", viewer: () => null });
    expect(mine.host.at).toEqual({ page: "plan", part: "checks" });
    mine.stop();
    const other = pagesInAddress({ post: "p_3", first: "start", viewer: () => null });
    expect(other.host.at).toBeUndefined();
    other.stop();
  });

  it("names the page on screen, adds a step for a link and none for the arrows, and keeps the app's own state", () => {
    const { host, stop: end } = pagesInAddress({ post: "p_2", first: "start", viewer: () => null });
    stop = end;
    const before = history.length;
    host.onMove!(move({ page: "plan", index: 1, how: "replace" }));
    expect(here()).toBe("/a/t_1?post=p_2&page=plan");
    expect(history.length).toBe(before);
    host.onMove!(move({ page: "sharing", part: "rules", index: 2, how: "push", depth: 1 }));
    expect(here()).toBe("/a/t_1?post=p_2&page=sharing&part=rules");
    expect(history.length).toBe(before + 1);
    expect(history.state).toEqual({ depth: 2, from: "/", czPages: 1, czContents: false });
    host.onMove!(move({ page: "start", index: 0, how: "replace", depth: 1 }));
    expect(here()).toBe("/a/t_1");
    expect(host.href!({ page: "plan", part: "checks" })).toBe("/a/t_1?post=p_2&page=plan&part=checks");
  });

  it("steps the viewer back on the browser's Back, once for each step the entry left behind", () => {
    const depth = { n: 0 };
    const v = fakeViewer(depth);
    const { host, stop: end } = pagesInAddress({ post: "p_2", first: "start", viewer: () => v });
    stop = end;
    depth.n = 2;
    host.onMove!(move({ page: "sharing", index: 2, how: "push", depth: 2 }));
    v.pageBack.mockImplementation(() => {
      depth.n--;
      host.onMove!(move({ page: "plan", index: 1, how: "back", depth: depth.n }));
      return true;
    });
    pop({ czPages: 1 }, "/a/t_1?post=p_2&page=plan");
    expect(v.pageBack).toHaveBeenCalledTimes(1);
    expect(v.openPage).not.toHaveBeenCalled();
    expect(here()).toBe("/a/t_1?post=p_2&page=plan");
  });

  it("opens the page an entry names on Forward", () => {
    const v = fakeViewer({ n: 0 });
    const { host, stop: end } = pagesInAddress({ post: "p_2", first: "start", viewer: () => v });
    stop = end;
    host.onMove!(move({ page: "start", index: 0, how: "back", depth: 0 }));
    pop({ czPages: 1 }, "/a/t_1?post=p_2&page=sharing&part=rules");
    expect(v.pageBack).not.toHaveBeenCalled();
    expect(v.openPage).toHaveBeenCalledWith({ page: "sharing", part: "rules" }, "push");
    host.onMove!(move({ page: "sharing", part: "rules", index: 2, how: "replace" }));
    pop({ czPages: 0 }, "/a/t_1");
    expect(v.openPage).toHaveBeenLastCalledWith({ page: "start" }, "replace");
  });

  it("stops listening when the post leaves the screen", () => {
    const v = fakeViewer({ n: 0 });
    pagesInAddress({ post: "p_2", first: "start", viewer: () => v }).stop();
    pop({ czPages: 0 }, "/a/t_1?page=plan");
    expect(v.openPage).not.toHaveBeenCalled();
  });

  it("keeps a copy's own address, which names no version", () => {
    history.replaceState(null, "", "/p/slug#plan");
    const copy = pagesInAddress({ first: "start", viewer: () => null, missing: "Page not in this copy." });
    stop = copy.stop;
    expect(copy.host.at).toEqual({ page: "plan" });
    expect(copy.host.missing).toBe("Page not in this copy.");
    copy.host.onMove!(move({ page: "sharing", part: "rules", index: 2, how: "push", depth: 1 }));
    expect(here()).toBe("/p/slug#sharing/rules");
    copy.host.onMove!(move({ page: "start", index: 0, how: "replace", depth: 1 }));
    expect(here()).toBe("/p/slug");
  });

  it("opens a copy on the place after the #, which also works without script", () => {
    history.replaceState(null, "", "/p/abc#plan/checks");
    const { host, stop: end } = pagesInAddress({ first: "start", viewer: () => null });
    stop = end;
    expect(host.at).toEqual({ page: "plan", part: "checks" });
    expect(host.href!({ page: "plan", part: "checks" })).toBe("/p/abc#plan/checks");
  });

  it("asks the browser to go back once, however often Back is pressed before it did", () => {
    const back = vi.spyOn(history, "back").mockImplementation(() => undefined);
    const v = fakeViewer({ n: 1 });
    const { host, stop: end } = pagesInAddress({ post: "p_2", first: "start", viewer: () => v });
    stop = end;
    host.onMove!(move({ page: "plan", index: 1, how: "push", depth: 1 }));
    host.back!();
    host.back!();
    expect(back).toHaveBeenCalledTimes(1);
    pop({ czPages: 0 }, "/a/t_1");
    host.back!();
    expect(back).toHaveBeenCalledTimes(2);
    back.mockRestore();
  });

  it("leaves an entry about another version to that version", () => {
    const v = fakeViewer({ n: 0 });
    let latest = true;
    const { host, stop: end } = pagesInAddress({ post: "p_2", latest: () => latest, first: "start", viewer: () => v });
    stop = end;
    pop({ czPages: 1 }, "/a/t_1?post=p_1&page=plan");
    latest = false;
    pop({ czPages: 0 }, "/a/t_1");
    expect(v.openPage).not.toHaveBeenCalled();
    host.onMove!(move({ page: "start", index: 0, how: "replace" }));
    expect(here()).toBe("/a/t_1?post=p_2");
  });

  it("opens Contents again on Forward", () => {
    const v = fakeViewer({ n: 0 });
    const { host, stop: end } = pagesInAddress({ post: "p_2", first: "start", viewer: () => v });
    stop = end;
    host.onMove!(move({ how: "push", depth: 1, contents: true }));
    expect(history.state).toMatchObject({ czPages: 1, czContents: true });
    host.onMove!(move({ how: "back", depth: 0 }));
    pop({ czPages: 1, czContents: true }, "/a/t_1");
    expect(v.pressPage).toHaveBeenCalledWith("contents");
    expect(v.openPage).not.toHaveBeenCalled();
  });
});
