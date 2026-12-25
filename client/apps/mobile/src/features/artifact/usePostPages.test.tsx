import { describe, expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { BackHandler } from "react-native";
import { usePostPages } from "./usePostPages";

const PAGES = ["start", "plan", "sharing"].map((id) => ({ id, title: id, parts: [] }));

function setup(postId = "p_1") {
  const scrollTo = jest.fn();
  const scroll = { current: { scrollTo } as never };
  const run = jest.fn<(js: string) => void>();
  return { scrollTo, scroll, run, postId };
}

describe("usePostPages", () => {
  it("tells the viewer where the screen's top is, only for a post with pages", async () => {
    const s = setup();
    const paged = await renderHook(() => usePostPages(s, { id: s.postId, pages: PAGES }));
    paged.result.current.viewer.inject.current = s.run;
    paged.result.current.viewer.onTop(300);
    expect(s.run).toHaveBeenLastCalledWith("window.__cz&&window.__cz.scrolled(-300);true;");
    paged.result.current.onScroll(420);
    expect(s.run).toHaveBeenLastCalledWith("window.__cz&&window.__cz.scrolled(120);true;");
    const flat = await renderHook(() => usePostPages(s, { id: s.postId, pages: [] }));
    const quiet = jest.fn<(js: string) => void>();
    flat.result.current.viewer.inject.current = quiet;
    flat.result.current.onScroll(420);
    expect(quiet).not.toHaveBeenCalled();
  });

  it("scrolls by what the viewer asks, and again once a longer page has grown", async () => {
    const s = setup();
    const { result } = await renderHook(() => usePostPages(s, { id: s.postId, pages: PAGES }));
    result.current.onScroll(400);
    result.current.viewer.onScrollBy(900);
    expect(s.scrollTo).toHaveBeenLastCalledWith({ y: 1300, animated: false });
    result.current.onScroll(700); // the page was too short: the scroll stopped early
    result.current.onContentSizeChange();
    expect(s.scrollTo).toHaveBeenCalledTimes(2);
    result.current.onContentSizeChange();
    expect(s.scrollTo).toHaveBeenCalledTimes(2);
    result.current.viewer.onScrollBy(-5000);
    expect(s.scrollTo).toHaveBeenLastCalledWith({ y: 0, animated: false });
    result.current.onScroll(0); // it got there: a later change of size moves nothing
    result.current.onContentSizeChange();
    expect(s.scrollTo).toHaveBeenCalledTimes(3);
  });

  it("goes back through the pages before leaving, with the arrow and with Android's Back", async () => {
    const s = setup();
    const listen = jest.spyOn(BackHandler, "addEventListener");
    const { result } = await renderHook(() => usePostPages(s, { id: s.postId, pages: PAGES }));
    result.current.viewer.inject.current = s.run;
    expect(result.current.back()).toBe(false);
    expect(listen).not.toHaveBeenCalled();
    await act(() => result.current.viewer.onPage({ type: "page", postId: "p_1", page: "plan", part: "checks", depth: 1, contents: false }));
    expect(result.current.query).toBe("?post=p_1&page=plan&part=checks");
    const onBack = listen.mock.calls.at(-1)?.[1] as () => boolean;
    expect(onBack()).toBe(true);
    expect(s.run).toHaveBeenLastCalledWith('window.__cz&&window.__cz.pageBack("p_1");true;');
    expect(result.current.back()).toBe(true);
    await act(() => result.current.viewer.onPage({ type: "page", postId: "p_1", page: "start", depth: 0, contents: false }));
    expect(result.current.back()).toBe(false);
    listen.mockRestore();
  });

  it("forgets the steps of a version that is no longer on screen", async () => {
    const s = setup();
    const { result, rerender } = await renderHook(({ id }: { id: string }) => usePostPages(s, { id, pages: PAGES }), {
      initialProps: { id: "p_1" },
    });
    await act(() => result.current.viewer.onPage({ type: "page", postId: "p_1", page: "plan", depth: 2, contents: false }));
    await rerender({ id: "p_2" });
    expect(result.current.back()).toBe(false);
    expect(result.current.query).toBe("");
    await act(() => result.current.viewer.onDraw()); // each change of version draws anew
    await rerender({ id: "p_1" });
    expect(result.current.back()).toBe(false);
  });

  it("passes scrolling on to what else hears it, and leaves through the bar when no step is left", async () => {
    const s = setup();
    const under = { scroll: s.scroll, onScroll: jest.fn(), onContentSizeChange: jest.fn() };
    const { result } = await renderHook(() => usePostPages(under, { id: s.postId, pages: PAGES }));
    result.current.onScroll(40);
    result.current.onContentSizeChange();
    expect(under.onScroll).toHaveBeenCalledWith(40);
    expect(under.onContentSizeChange).toHaveBeenCalledTimes(1);

    const leave = jest.fn();
    result.current.bar(leave).onBack();
    expect(leave).toHaveBeenCalledTimes(1);
    expect(result.current.bar(leave).backInPages).toBe(false);
    await act(() => result.current.viewer.onPage({ type: "page", postId: "p_1", page: "plan", depth: 1, contents: false }));
    result.current.bar(leave).onBack();
    expect(leave).toHaveBeenCalledTimes(1);
    expect(result.current.bar(leave).backInPages).toBe(true);
    expect(result.current.bar(leave).linkQuery).toBe("?post=p_1&page=plan");
  });

  it("forgets the steps when the post is drawn again, and says where the screen is", async () => {
    const s = setup();
    const { result } = await renderHook(() => usePostPages(s, { id: s.postId, pages: PAGES }));
    result.current.viewer.inject.current = s.run;
    await act(() => result.current.viewer.onPage({ type: "page", postId: "p_1", page: "plan", depth: 2, contents: false }));
    result.current.onScroll(50);
    s.run.mockClear();
    await act(() => result.current.viewer.onDraw());
    expect(s.run).toHaveBeenLastCalledWith("window.__cz&&window.__cz.scrolled(50);true;");
    expect(result.current.back()).toBe(false);
    expect(result.current.nav?.index).toBe(1);
  });

  it("feeds the bar over the pages, and sends its presses to the viewer", async () => {
    const s = setup();
    const { result } = await renderHook(() => usePostPages(s, { id: s.postId, pages: PAGES }));
    result.current.viewer.inject.current = s.run;
    expect(result.current.nav).toBeNull();
    await act(() => result.current.viewer.onPage({ type: "page", postId: "p_1", page: "plan", depth: 1, contents: true }));
    expect(result.current.nav).toMatchObject({ index: 1, count: 3, contents: true });
    result.current.nav?.press("contents");
    expect(s.run).toHaveBeenLastCalledWith('window.__cz&&window.__cz.pressPage("p_1","contents");true;');
  });

  it("links to the first page of the latest version without naming either, and names an older version", async () => {
    const s = setup();
    const first = { type: "page", postId: "p_1", page: "start", depth: 0, contents: false } as const;
    const { result, rerender } = await renderHook(
      ({ latest }: { latest: boolean }) => usePostPages(s, { id: s.postId, pages: PAGES, latest }),
      { initialProps: { latest: true } },
    );
    await act(() => result.current.viewer.onPage(first));
    expect(result.current.query).toBe("");
    await rerender({ latest: false });
    expect(result.current.query).toBe("?post=p_1");
  });
});
