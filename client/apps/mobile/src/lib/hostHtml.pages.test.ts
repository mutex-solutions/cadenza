// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import { buildHostHtml } from "./hostHtml";
import { parseBridgeMessage } from "./bridge";

interface PagesHost {
  at?: { page: string };
  ownBar?: boolean;
  onMove: (m: { page: string; part?: string; depth: number; contents?: boolean }) => void;
  scroller: { top: () => number; by: (dy: number) => void };
}
interface Bridge {
  render: (posts: { id: string; attachments: unknown[] }[], at?: Record<string, { page: string; part?: string }>) => void;
  openPage: (postId: string, place: object, how: string) => void;
  pressPage: (postId: string, what: string) => void;
  scrolled: (y: number) => void;
  pageBack: (postId: string) => void;
}

/** Runs the host page's bridge with a viewer that remembers what each post is drawn with. */
function boot(viewer: object = {}) {
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k", nonce: "n1" });
  const script = [...html.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/g)].at(-1)?.[1] ?? "";
  document.body.innerHTML = '<div id="posts"></div>';
  const sent: string[] = [];
  const drawn: { pages?: PagesHost; resolveFile?: unknown }[] = [];
  const loaders: Record<string, unknown> = {};
  const w = window as unknown as Record<string, unknown>;
  w.ReactNativeWebView = { postMessage: (m: string) => sent.push(m) };
  w.CadenzaViewer = {
    renderPost: (_box: unknown, _attachments: unknown, opts: { pages?: PagesHost }) => {
      drawn.push(opts);
      return { destroy: () => undefined, ...viewer };
    },
    setLazyLoaders: (l: Record<string, unknown>) => Object.assign(loaders, l),
  };
  new Function(script)();
  const messages = (type: string) => sent.map((m) => parseBridgeMessage(m)).filter((m) => m?.type === type);
  return { cz: w.__cz as Bridge, messages, drawn, loaders };
}

describe("the host page and a paged post", () => {
  it("shows no [A] letters on the parts of a paged post", () => {
    expect(buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k", nonce: "n1" })).toContain(
      "#posts .cz-paged .cz-slot>h3::before{display:none}",
    );
  });

  it("gets the pages part from the app, like charts", () => {
    expect(typeof boot().loaders.pages).toBe("function");
  });

  it("tells the app each move, in a form the app accepts", () => {
    const { cz, drawn, messages } = boot();
    cz.render([{ id: "p_1", attachments: [] }]);
    expect(drawn[0]?.resolveFile).toBeTypeOf("function");
    drawn[0]?.pages?.onMove({ page: "plan", part: "checks", depth: 1 });
    drawn[0]?.pages?.onMove({ page: "start", depth: 0, contents: true });
    expect(messages("page")).toEqual([
      { type: "page", postId: "p_1", page: "plan", part: "checks", depth: 1, contents: false },
      { type: "page", postId: "p_1", page: "start", depth: 0, contents: true },
    ]);
  });

  it("scrolls through the app: it hears where the screen's top is and asks for each move", () => {
    const { cz, drawn, messages } = boot();
    cz.render([{ id: "p_1", attachments: [] }]);
    const s = drawn[0]?.pages?.scroller;
    expect(s?.top()).toBe(0);
    cz.scrolled(340);
    expect(s?.top()).toBe(340);
    s?.by(-120.6);
    expect(messages("scrollBy")).toEqual([{ type: "scrollBy", px: -121 }]);
  });

  it("steps back in the post the app names, and does nothing with a viewer from before pages", () => {
    const pageBack = vi.fn();
    const now = boot({ pageBack });
    now.cz.render([{ id: "p_1", attachments: [] }]);
    now.cz.pageBack("p_1");
    now.cz.pageBack("p_other");
    expect(pageBack).toHaveBeenCalledOnce();
    const old = boot();
    old.cz.render([{ id: "p_1", attachments: [] }]);
    expect(() => old.cz.pageBack("p_1")).not.toThrow();
  });

  it("draws each post on the page the app names, with the app's own bar", () => {
    const { cz, drawn } = boot();
    cz.render(
      [
        { id: "p_1", attachments: [] },
        { id: "p_2", attachments: [] },
      ],
      { p_1: { page: "plan" } },
    );
    expect(drawn.map((d) => d.pages?.at)).toEqual([{ page: "plan" }, undefined]);
    expect(drawn[0]?.pages?.ownBar).toBe(true);
  });

  it("opens a page and presses a button of the bar in the post the app names", () => {
    const openPage = vi.fn();
    const pressPage = vi.fn();
    const { cz } = boot({ openPage, pressPage });
    cz.render([{ id: "p_1", attachments: [] }]);
    cz.openPage("p_1", { page: "plan", part: "checks" }, "push");
    cz.openPage("p_other", { page: "plan" }, "push");
    cz.pressPage("p_1", "contents");
    expect(openPage.mock.calls).toEqual([[{ page: "plan", part: "checks" }, "push"]]);
    expect(pressPage.mock.calls).toEqual([["contents"]]);
  });
});
