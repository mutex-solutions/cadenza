// Heavy: vega-embed, vega and vega-lite. Loaded only when a chart scrolls into view.
import embed from "vega-embed";
import * as vega from "vega";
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
 * The spec without `usermeta`: vega-embed reads `usermeta.embedOptions` and
 * lets them override the options below (actions menu, eval), so an agent's
 * spec never gets to set them (M14).
 */
function withoutUsermeta(spec: unknown): unknown {
  if (!spec || typeof spec !== "object" || Array.isArray(spec) || !("usermeta" in spec)) return spec;
  const { usermeta: _dropped, ...rest } = spec as Record<string, unknown>;
  return rest;
}

/** Keys that make a Vega-Lite spec a composition, which can't be sized to its container. */
const COMPOSED = ["facet", "repeat", "concat", "hconcat", "vconcat"];

/** The default chart height in pixels when a spec doesn't set one. */
const DEFAULT_HEIGHT = 240;

/**
 * A single-view Vega-Lite spec that sets no width fills the post's width,
 * and gets a moderate height: Vega-Lite's own defaults draw a few ordinal
 * points about 60 px wide and 300 px tall. Vega specs (marks) and
 * compositions keep their own sizing.
 * @internal Exported for its tests.
 */
export function sizedToContainer(spec: unknown): unknown {
  if (!spec || typeof spec !== "object" || Array.isArray(spec)) return spec;
  const s = spec as Record<string, unknown>;
  if ("marks" in s || COMPOSED.some((k) => k in s)) return spec;
  return {
    ...s,
    ...("width" in s ? {} : { width: "container", autosize: s.autosize ?? { type: "fit-x", contains: "padding" } }),
    ...("height" in s ? {} : { height: DEFAULT_HEIGHT }),
  };
}

export async function renderChart(el: HTMLElement, spec: unknown): Promise<void> {
  const dark = el.ownerDocument.defaultView?.matchMedia?.("(prefers-color-scheme: dark)").matches ?? false;
  await embed(el, sizedToContainer(withoutUsermeta(spec)) as Parameters<typeof embed>[1], {
    // No eval: expressions run through vega's interpreter, so charts work under a
    // CSP without 'unsafe-eval' (the Android WebView). With ast: true, vega-embed
    // uses its own bundled expressionInterpreter (vega-interpreter) as `expr`.
    ast: true,
    actions: false,
    renderer: "svg",
    loader: offlineLoader(),
    // The page's own background shows through: the dark theme's grey card
    // looks like a hole in a dark page.
    config: { background: "transparent" },
    ...(dark ? { theme: "dark" as const } : {}),
  });
}
