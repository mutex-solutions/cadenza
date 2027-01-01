// @vitest-environment happy-dom
// The viewer page when the server refuses the viewer's script, or a part of it, for a while.
import { afterEach, describe, expect, it, vi } from "vitest";
import { buildHostHtml } from "./hostHtml";

type Sent = { type: string; message?: string; name?: string; id?: number; again?: boolean };
interface Bridge {
  render: (posts: { id: string; attachments: unknown[] }[]) => void;
  part: (name: string, text: string | null) => void;
  again: () => void;
  server: (away: boolean) => void;
  resolved: (id: number, answer: string | null, status?: number) => void;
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

describe("a file that didn't load", () => {
  interface Opts {
    resolveFile: (sha256: string, name?: string, again?: boolean) => Promise<string>;
    away: () => boolean;
  }
  /** The page with a viewer that only keeps what it is given. */
  function drawn(more: object) {
    let opts: Opts | undefined;
    const renderPost = (_: unknown, __: unknown, o: Opts) => {
      opts = o;
      return { destroy: () => undefined };
    };
    w.CadenzaViewer = { renderPost, setLazyLoaders: () => undefined, ...more };
    const page = boot(Infinity, {});
    page.cz.render([{ id: "p1", attachments: [] }]);
    return { ...page, opts: opts! };
  }

  it("is asked for by a new link where the viewer wants one, and its refusal keeps the server's status", async () => {
    const { cz, sent, opts } = drawn({});
    const first = opts.resolveFile("a", "page.html");
    const second = opts.resolveFile("a", "page.html", true);
    const asked = sent.filter((m) => m.type === "resolve");
    expect(asked.map((m) => m.again)).toEqual([undefined, true]);
    cz.resolved(asked[0]!.id!, null);
    cz.resolved(asked[1]!.id!, null, 404);
    expect(await first.catch((e: { status?: number }) => e.status)).toBeUndefined();
    expect(await second.catch((e: { status?: number }) => e.status)).toBe(404);
  });

  it("is asked for when the app says that the server answers again, once each time", () => {
    const loadMissed = vi.fn();
    const { cz, opts } = drawn({ loadMissed });
    expect(opts.away()).toBe(false);
    cz.server(false);
    cz.server(true);
    cz.server(true);
    expect(opts.away()).toBe(true);
    expect(loadMissed).not.toHaveBeenCalled();
    cz.server(false);
    cz.server(false);
    expect(opts.away()).toBe(false);
    expect(loadMissed).toHaveBeenCalledTimes(1);
  });

  it("stays as it was with a viewer from an older server, and without one", () => {
    const { cz } = drawn({});
    cz.server(true);
    expect(() => cz.server(false)).not.toThrow();
    delete w.CadenzaViewer;
    const none = boot(Infinity, {});
    none.cz.server(true);
    expect(() => none.cz.server(false)).not.toThrow();
  });
});
