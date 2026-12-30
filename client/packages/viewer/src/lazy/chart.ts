// Heavy: vega-embed, vega and vega-lite. Loaded only when a chart scrolls into view.
import embed from "vega-embed";
import * as vega from "vega";
import { madeTooMany } from "./chart-rows.ts";
import { delimitedReaders } from "./delimited.ts";

// vega exports formats() (from vega-loader) but its types leave it out.
const { formats } = vega as unknown as { formats(name: string, reader: unknown): void };
for (const [name, read] of Object.entries(delimitedReaders)) formats(name, read);

/** Charts draw only the data inside the spec; nothing is fetched from the network. */
function offlineLoader() {
  const l = vega.loader();
  const refuse = async (): Promise<never> => {
    throw new Error("charts can't load data from the network; put the data in the spec");
  };
  l.load = refuse;
  l.sanitize = refuse;
  return l;
}

/**
 * The spec without `usermeta`: vega-embed lets `usermeta.embedOptions` override the options below (actions menu,
 * eval), so an agent's spec never gets to set them.
 */
function withoutUsermeta(spec: unknown): unknown {
  if (!spec || typeof spec !== "object" || Array.isArray(spec) || !("usermeta" in spec)) return spec;
  const { usermeta: _dropped, ...rest } = spec as Record<string, unknown>;
  return rest;
}

/** Keys that make a Vega-Lite spec a composition, which can't be sized to its container. */
const COMPOSED = ["facet", "repeat", "concat", "hconcat", "vconcat"];

const DEFAULT_HEIGHT = 180;

/**
 * A single-view Vega-Lite spec with no width fills the post's width and gets a moderate height: Vega-Lite's own
 * defaults draw a few ordinal points about 60 px wide and 300 px tall.
 * @internal Exported for its tests.
 */
export function sizedToContainer(spec: unknown): unknown {
  if (!spec || typeof spec !== "object" || Array.isArray(spec)) return spec;
  const s = spec as Record<string, unknown>;
  if ("marks" in s || COMPOSED.some((k) => k in s)) return spec;
  // Vega-Lite expands these channels into facets. A container width would leave their cells zero pixels wide.
  const { encoding } = s;
  if (!("width" in s) && encoding && typeof encoding === "object" && ("column" in encoding || "row" in encoding || "facet" in encoding)) {
    return spec;
  }
  const sized = { height: DEFAULT_HEIGHT, ...s };
  if ("width" in s) return sized;
  return { ...sized, width: "container", autosize: s.autosize ?? { type: "fit-x", contains: "padding" } };
}

/** Takes down the chart an element had: it listens to the window's size. */
const takeDown = new WeakMap<HTMLElement, () => void>();

/** `look` gives the colors and type to draw with. An older viewer.js gives none: then the chart brings its own page. */
export async function renderChart(
  el: HTMLElement,
  spec: unknown,
  look?: () => Record<string, unknown>,
  signal?: AbortSignal,
): Promise<void> {
  takeDown.get(el)?.();
  const drawn = await embed(el, sizedToContainer(withoutUsermeta(spec)) as Parameters<typeof embed>[1], {
    // No eval: with ast: true, vega-embed runs expressions through its bundled vega-interpreter, so charts work
    // under a CSP without 'unsafe-eval' (the Android WebView).
    ast: true,
    actions: false,
    renderer: "svg",
    loader: offlineLoader(),
    // The page's own background shows through: the dark theme's grey card looks like a hole in a dark page.
    config: look?.() ?? { background: "#fff" },
  });
  // Vega only logs what stops a chart, and leaves it half drawn.
  if (madeTooMany(drawn.view)) {
    drawn.finalize();
    throw new Error("the chart makes too many rows");
  }
  // Its values stand beside it as a table (blocks/chartWords.ts). Only the picture: a chart can have fields of its own.
  if (el.dataset.said === "") {
    el.querySelector("svg")?.setAttribute("aria-hidden", "true");
    // Vega calls the box around it a picture too.
    for (const name of ["role", "aria-label", "aria-roledescription"]) el.removeAttribute(name);
  }
  const stop = () => {
    signal?.removeEventListener("abort", stop);
    takeDown.delete(el);
    drawn.finalize();
  };
  if (signal?.aborted) stop();
  else {
    takeDown.set(el, stop);
    signal?.addEventListener("abort", stop);
  }
}
