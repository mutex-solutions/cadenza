// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { readJson } from "@cadenza/app-transport";
import { buildHostHtml } from "./hostHtml";

type Loader = () => Promise<unknown>;
type Sent = { type: string; name?: string; id?: number; sha256?: string };
interface Bridge {
  render: (posts: { id: string; attachments: unknown[] }[]) => void;
  part: (name: string, text: string | null) => void;
  resolved: (id: number, answer: string | null) => void;
}
interface ViewerOptions {
  fetchText: (url: string, signal?: AbortSignal) => Promise<string>;
}

/**
 * Runs the host page's bridge in this DOM with a viewer that takes lazy loaders and remembers the options a post is
 * drawn with; scripts with text run when added.
 */
function boot() {
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k", nonce: "n1" });
  const script = [...html.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/g)].at(-1)?.[1] ?? "";
  document.head.innerHTML = "";
  document.body.innerHTML = '<div id="posts"></div>';
  const sent: Sent[] = [];
  const drawn: ViewerOptions[] = [];
  const w = window as unknown as Record<string, unknown>;
  delete w.CadenzaViewerLazy;
  w.ReactNativeWebView = { postMessage: (m: string) => sent.push(JSON.parse(m) as Sent) };
  const loaders: Record<string, Loader> = {};
  w.CadenzaViewer = {
    renderPost: (_box: unknown, _attachments: unknown, opts: ViewerOptions) => {
      drawn.push(opts);
      return { destroy: () => undefined };
    },
    setLazyLoaders: (l: Record<string, Loader>) => Object.assign(loaders, l),
  };
  const srcs: string[] = [];
  const add = document.head.appendChild.bind(document.head);
  // This DOM loads no script files: one with a src fails as soon as it is added, as it does with no connection.
  document.head.appendChild = <T extends Node>(n: T): T => {
    const s = n as unknown as HTMLScriptElement;
    if (s.tagName === "SCRIPT" && s.text) new Function(s.text)();
    if (s.tagName === "SCRIPT" && s.getAttribute("src")) srcs.push(s.getAttribute("src") ?? "");
    return add(n);
  };
  new Function(script)();
  return { cz: w.__cz as Bridge, sent, loaders, srcs, drawn };
}

describe("the host page's viewer parts", () => {
  it("asks the app for a part and runs the text it gives", async () => {
    const { cz, sent, loaders } = boot();
    const chart = loaders.chart?.();
    expect(sent.filter((m) => m.type === "part")).toEqual([{ type: "part", name: "chart", k: "k" }]);
    cz.part("chart", "window.CadenzaViewerLazy={chart:{renderChart:function(){}}}");
    await expect(chart).resolves.toEqual({ renderChart: expect.any(Function) as unknown });
    // Once here, the part isn't asked for again.
    await expect(loaders.chart?.()).resolves.toEqual({ renderChart: expect.any(Function) as unknown });
    expect(sent.filter((m) => m.type === "part")).toHaveLength(1);
  });

  it("falls back to the server's address when the app has none, and fails when that fails too", async () => {
    const { cz, loaders, srcs } = boot();
    const diagram = loaders.diagram?.();
    cz.part("diagram", null);
    await expect(diagram).rejects.toThrow("diagram did not load");
    expect(srcs).toEqual(["/viewer/viewer-diagram.js"]);
    expect(document.head.querySelector("script[src]")).toBeNull();
  });
});

describe("the host page's text of a kept file", () => {
  const SHA = "a".repeat(64);
  const options = () => {
    const page = boot();
    page.cz.render([{ id: "p1", attachments: [] }]);
    const opts = page.drawn[0];
    if (!opts) throw new Error("no post was drawn");
    return { ...page, opts };
  };

  it("asks the app for the text of a kept file, an empty one too, and fails when the app has none", async () => {
    const { cz, sent, opts } = options();
    const notes = opts.fetchText(`cadenza-kept:${SHA}`);
    const empty = opts.fetchText(`cadenza-kept:${SHA}`);
    const gone = opts.fetchText(`cadenza-kept:${SHA}`);
    const asked = sent.filter((m) => m.type === "read");
    expect(asked.map((m) => m.sha256)).toEqual([SHA, SHA, SHA]);
    const [a, b, c] = asked.map((m) => m.id ?? 0);
    cz.resolved(a ?? 0, "# Notes");
    cz.resolved(b ?? 0, "");
    cz.resolved(c ?? 0, null);
    await expect(notes).resolves.toBe("# Notes");
    await expect(empty).resolves.toBe("");
    await expect(gone).rejects.toThrow("file unavailable");
  });

  it("reads any other link from where it points, and fails on an answer that isn't the file", async () => {
    const { sent, opts } = options();
    const asked: string[] = [];
    const real = globalThis.fetch;
    globalThis.fetch = (async (url: string) => {
      asked.push(url);
      return url.endsWith("gone") ? new Response("no", { status: 404 }) : new Response("a,b");
    }) as typeof fetch;
    try {
      await expect(opts.fetchText("https://cz.example.com/files/x?sig=1")).resolves.toBe("a,b");
      await expect(opts.fetchText("https://cz.example.com/files/gone")).rejects.toThrow("404");
    } finally {
      globalThis.fetch = real;
    }
    expect(asked).toEqual(["https://cz.example.com/files/x?sig=1", "https://cz.example.com/files/gone"]);
    expect(sent.filter((m) => m.type === "read")).toEqual([]);
  });
});

describe("the host page's text of any other file", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("is read by the viewer, which stops when it takes too long, when the viewer can", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("read by the page itself")),
    );
    const page = boot();
    const fetchText = vi.fn(async () => "a,b");
    (window as unknown as { CadenzaViewer: Record<string, unknown> }).CadenzaViewer.fetchText = fetchText;
    page.cz.render([{ id: "p1", attachments: [] }]);
    const { signal } = new AbortController();
    await expect(page.drawn[0]?.fetchText("https://cz.example.com/files/x", signal)).resolves.toBe("a,b");
    expect(fetchText).toHaveBeenCalledWith("https://cz.example.com/files/x", signal);
  });
});

describe("the page's height", () => {
  it("is not told before the posts are here, so a page loaded again keeps the reader's place", () => {
    const { cz, sent } = boot();
    const heights = () => sent.filter((m) => m.type === "height");
    // An empty page is as tall as its padding.
    let height = 34;
    document.getElementById("posts")!.getBoundingClientRect = () => ({ height }) as DOMRect;
    window.dispatchEvent(new Event("load"));
    expect(heights()).toEqual([]);
    height = 640;
    cz.render([]);
    window.dispatchEvent(new Event("load"));
    expect(heights()).toEqual([{ type: "height", px: 640, k: "k" }]);
  });
});

describe("numbers with more digits than a JavaScript number holds", () => {
  const drawnBy = (viewer: object) => {
    const page = boot();
    const drawn: unknown[] = [];
    Object.assign((window as unknown as { CadenzaViewer: object }).CadenzaViewer, viewer, {
      renderPost: (_: unknown, attachments: unknown) => void drawn.push(attachments),
    });
    const text = `[{"index":1,"data":{"n":[9007199254740993,1e400,-0.0,-1.5e-400,5],"words":["12345678901234567890","\u2063\u2060no"]}}]`;
    const attachments = readJson(text) as unknown[];
    page.cz.render([{ id: "p1", attachments }]);
    return [drawn[0], attachments, JSON.parse(text) as unknown] as const;
  };

  it("go as they were written to a viewer that knows them", () => {
    const [drawn, given] = drawnBy({ writtenNumbers: true });
    expect(drawn).toEqual(given);
    expect(JSON.stringify(drawn)).toContain("9007199254740993");
  });

  it("go as plain numbers to one from an older server, as an older app gives them", () => {
    const [drawn, , plain] = drawnBy({});
    expect(JSON.stringify(drawn)).toBe(JSON.stringify(plain));
    expect(JSON.stringify(drawn)).toContain("9007199254740992,null,0,0,5");
  });
});
