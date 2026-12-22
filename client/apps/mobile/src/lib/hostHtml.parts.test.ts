// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { buildHostHtml } from "./hostHtml";

type Loader = () => Promise<unknown>;

/** Runs the host page's bridge in this DOM with a viewer that takes lazy loaders; scripts with text run when added. */
function boot() {
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k" });
  const script = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)].at(-1)?.[1] ?? "";
  document.head.innerHTML = "";
  document.body.innerHTML = '<div id="posts"></div>';
  const sent: { type: string; name?: string }[] = [];
  const w = window as unknown as Record<string, unknown>;
  delete w.CadenzaViewerLazy;
  w.ReactNativeWebView = { postMessage: (m: string) => sent.push(JSON.parse(m) as { type: string }) };
  const loaders: Record<string, Loader> = {};
  w.CadenzaViewer = {
    renderPost: () => ({ destroy: () => undefined }),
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
  return { cz: w.__cz as { part: (name: string, text: string | null) => void }, sent, loaders, srcs };
}

describe("the host page's viewer parts", () => {
  it("asks the app for a part and runs the text it gives", async () => {
    const { cz, sent, loaders } = boot();
    const chart = loaders.chart?.();
    expect(sent.filter((m) => m.type === "part")).toEqual([{ type: "part", name: "chart", k: "k" }]);
    cz.part("chart", "window.CadenzaViewerLazy={chart:{renderChart:1}}");
    await expect(chart).resolves.toEqual({ renderChart: 1 });
    // Once here, the part isn't asked for again.
    await expect(loaders.chart?.()).resolves.toEqual({ renderChart: 1 });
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
