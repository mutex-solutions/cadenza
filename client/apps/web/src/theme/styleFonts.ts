import type { Look } from "@cadenza/tokens";
import { untilLoaded } from "../app/staleChunks.ts";

/**
 * The faces a style brings, as separate stylesheets: a visit downloads only the
 * picked style's @font-face rules, and the browser then fetches only the
 * WOFF2 files the page uses. Terminal and Slate use the font pairs already in
 * fonts.css.
 */
const LOADERS: Partial<Record<Look["style"], () => Promise<unknown>>> = {
  graphite: () => import("./styles/graphite.css"),
  redpencil: () => import("./styles/redpencil.css"),
  studio: () => import("./styles/studio.css"),
  soft: () => import("./styles/soft.css"),
};

const loaded = new Set<string>();

/** Loads a style's faces once; a failure leaves the system fallbacks in place. */
export function loadStyleFonts(style: Look["style"]): void {
  const load = LOADERS[style];
  if (!load || loaded.has(style)) return;
  loaded.add(style);
  untilLoaded(load).catch(() => loaded.delete(style));
}
