// @vitest-environment happy-dom
// The viewer page when the server refuses the viewer's script, or a part of it, for a while.
import { afterEach, describe, expect, it, vi } from "vitest";
import { buildHostHtml } from "./hostHtml";

type Sent = { type: string; message?: string; name?: string };
interface Bridge {
  render: (posts: { id: string; attachments: unknown[] }[]) => void;
  part: (name: string, text: string | null) => void;
  again: () => void;
}
const REFUSED = "Couldn't load the viewer from the server. Check your connection and open the artifact again.";
const w = window as unknown as Record<string, unknown>;
const add = document.head.appendChild;

afterEach(() => {
  document.head.appendChild = add;
  delete w.CadenzaViewer;
  delete w.CadenzaViewerLazy;
});

/** The page without a viewer, and a server that answers each file 503 so many times, then with the file. */
function boot(refusals: number, files: Record<string, () => void>) {
  document.head.innerHTML = "";
  document.body.innerHTML = '<div id="posts"></div>';
  const sent: Sent[] = [];
  const asked: string[] = [];
  w.ReactNativeWebView = { postMessage: (m: string) => sent.push(JSON.parse(m) as Sent) };
  document.head.appendChild = <T extends Node>(n: T): T => {
    const s = n as unknown as HTMLScriptElement;
    const src = s.getAttribute?.("src");
    if (!src) return add.call(document.head, n) as T;
    asked.push(src);
    const refused = asked.filter((a) => a === src).length <= refusals;
    queueMicrotask(() => {
      if (!refused) files[src]?.();
      s.dispatchEvent(new Event(refused ? "error" : "load"));
    });
    return n;
  };
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k", nonce: "n1" });
  new Function([...html.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/g)].at(-1)?.[1] ?? "")();
  const count = (type: string) => sent.filter((m) => m.type === type).length;
  return { cz: w.__cz as Bridge, sent, asked, count, text: () => document.getElementById("posts")!.textContent };
}

const settle = () => new Promise((r) => setTimeout(r, 0));

describe("a refused viewer", () => {
  const VIEWER = "/viewer/viewer.js";
  const POSTS = [{ id: "p1", attachments: [] }];

  it("is asked for again, keeps its message meanwhile, and starts the page over once it is there", async () => {
    const setLazyLoaders = vi.fn();
    const renderPost = vi.fn((box: HTMLElement) => {
      box.textContent = "Drawn";
      return { destroy: () => undefined };
    });
    const { cz, asked, count, text } = boot(2, { [VIEWER]: () => (w.CadenzaViewer = { renderPost, setLazyLoaders }) });
    cz.render(POSTS);
    expect(text()).toBe(REFUSED);
    expect(count("error")).toBe(1);
    for (const errors of [2, 3]) {
      cz.again();
      cz.again(); // one question at a time
      await settle();
      expect(text()).toBe(REFUSED);
      expect(count("error")).toBe(errors);
      expect(count("ready")).toBe(1);
    }
    cz.again();
    await settle();
    expect(asked).toEqual([VIEWER, VIEWER, VIEWER]);
    expect(count("error")).toBe(3);
    expect(count("ready")).toBe(2);
    expect(setLazyLoaders).toHaveBeenCalledTimes(1);
    // The app draws a page that says it is ready.
    cz.render(POSTS);
    expect(text()).toBe("Drawn");
    cz.again();
    await settle();
    expect(asked).toHaveLength(3);
  });

  it("asks for nothing by itself", async () => {
    const { cz, asked } = boot(Infinity, {});
    cz.render(POSTS);
    await settle();
    expect(asked).toEqual([]);
  });
});

describe("a refused part of the viewer", () => {
  it("tells the app when a chart or diagram waits for it, and has the viewer draw what it missed", async () => {
    const loaders: Record<string, () => Promise<unknown>> = {};
    const drawMissed = vi.fn();
    w.CadenzaViewer = { setLazyLoaders: (l: typeof loaders) => Object.assign(loaders, l), drawMissed };
    const { cz, count } = boot(Infinity, {});
    for (const [name, errors] of [
      ["diagram", 1],
      ["chart", 2],
      // The page does without these.
      ["pages", 2],
    ] as const) {
      const part = loaders[name]!();
      cz.part(name, null);
      await expect(part).rejects.toThrow(`${name} did not load`);
      expect(count("error")).toBe(errors);
    }
    cz.again();
    expect(drawMissed).toHaveBeenCalledTimes(1);
  });
});
