// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from "vitest";
import { buildHostHtml, hostLook } from "./hostHtml";

type Draw = (el: HTMLElement, source: string) => Promise<void>;
type Part = Record<string, Draw>;
interface Bridge {
  look: (theme: string, css: string) => void;
  part: (name: string, text: string | null) => void;
}

/** Draws with the light or dark it finds when it first draws, as the diagram code does. */
const PART = (name: string, method: string) => `(function () {
  var dark;
  var lazy = window.CadenzaViewerLazy = window.CadenzaViewerLazy || {};
  lazy.${name} = { ${method}: function (el, source) {
    if (dark === undefined) dark = matchMedia("(prefers-color-scheme: dark)").matches;
    el.innerHTML = "<svg>" + source + (dark ? " dark" : " light") + "</svg>";
    return Promise.resolve();
  } };
})();`;

let asked: string[] = [];
let loaders: Record<string, () => Promise<Part>> = {};
let kept = true;
function boot(): Bridge {
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k" });
  const script = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)].at(-1)?.[1] ?? "";
  document.documentElement.setAttribute("data-theme", "light");
  document.head.innerHTML = '<style id="look"></style>';
  document.body.innerHTML = '<main id="posts"></main>';
  asked = [];
  loaders = {};
  kept = true;
  const w = window as unknown as Record<string, unknown>;
  delete w.CadenzaViewerLazy;
  // Every element shows, at once.
  w.IntersectionObserver = undefined;
  w.ReactNativeWebView = {
    postMessage: (raw: string) => {
      const m = JSON.parse(raw) as { type: string; name: string };
      if (m.type !== "part") return;
      asked.push(m.name);
      const text = kept ? PART(m.name, m.name === "chart" ? "renderChart" : "renderDiagram") : null;
      queueMicrotask(() => (w.__cz as Bridge).part(m.name, text));
    },
  };
  w.CadenzaViewer = { setLazyLoaders: (l: typeof loaders) => Object.assign(loaders, l) };
  const add = document.head.appendChild.bind(document.head);
  document.head.appendChild = <T extends Node>(n: T): T => {
    const s = n as unknown as HTMLScriptElement;
    if (s.text) new Function(s.text)();
    const added = add(n);
    if (s.getAttribute("src")) queueMicrotask(() => s.onerror?.(new Event("error")));
    return added;
  };
  new Function(script)();
  return w.__cz as Bridge;
}

const dark = hostLook({ theme: "dark" });
const settled = () => new Promise((done) => setTimeout(done));

describe("another look for the open page", () => {
  let cz: Bridge;
  const canvas = async (name: "chart" | "diagram", source: string) => {
    const el = document.createElement("div");
    document.getElementById("posts")!.append(el);
    const m = await loaders[name]!();
    await m[name === "chart" ? "renderChart" : "renderDiagram"]!(el, source);
    return el;
  };
  beforeEach(() => {
    cz = boot();
  });

  it("changes the styles and leaves the text as it is", () => {
    const text = document.createElement("p");
    document.getElementById("posts")!.append(text);
    cz.look(dark.theme, dark.css);
    expect(document.getElementById("look")!.textContent).toContain("color-scheme:dark");
    expect(document.documentElement.getAttribute("data-theme")).toBe("dark");
    expect(document.getElementById("posts")!.firstChild).toBe(text);
  });

  it("draws charts and diagrams again in it, as wide as they were", async () => {
    const chart = await canvas("chart", "sales");
    const diagram = await canvas("diagram", "flow");
    const second = await canvas("diagram", "tree");
    diagram.querySelector("svg")!.style.minWidth = "300px";
    expect([diagram.textContent, asked]).toEqual(["flow light", ["chart", "diagram"]]);
    cz.look(dark.theme, dark.css);
    await settled();
    expect(chart.querySelector("svg")).toBeTruthy();
    expect([diagram.textContent, second.textContent]).toEqual(["flow dark", "tree dark"]);
    expect(diagram.querySelector("svg")!.style.minWidth).toBe("300px");
    expect(diagram.style.minHeight).toBe("");
    // The code for diagrams takes light or dark once, so it came again, once.
    expect(asked).toEqual(["chart", "diagram", "diagram"]);
  });

  it("draws a diagram's web address again so that a copy of it works", async () => {
    // The viewer breaks addresses for the diagram code, and mends the words after the first drawing.
    const diagram = await canvas("diagram", "<text>https\u2060:/\u2060/example.org</text></svg><style>a\u2060b</style><svg>");
    const chart = await canvas("chart", "a\u2060b");
    cz.look(dark.theme, dark.css);
    await settled();
    expect(diagram.querySelector("text")!.textContent).toBe("https://example.org");
    // One in a style stays broken, or the browser would load it.
    expect(diagram.querySelector("style")!.textContent).toBe("a\u2060b");
    // A chart's words are as they were written.
    expect(chart.textContent).toBe("a\u2060b light");
  });

  it("keeps a diagram when its code can't be had again", async () => {
    const diagram = await canvas("diagram", "flow");
    kept = false;
    cz.look(dark.theme, dark.css);
    await settled();
    expect(diagram.textContent).toBe("flow light");
  });
});
