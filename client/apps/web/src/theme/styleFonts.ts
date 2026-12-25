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

const loading = new Map<string, Promise<void>>();

/** Loads a style's faces once; resolves when they can be used. A failure leaves the system fallbacks in place. */
export function loadStyleFonts(style: Look["style"]): Promise<void> {
  const load = LOADERS[style];
  if (!load) return Promise.resolve();
  let faces = loading.get(style);
  if (!faces) {
    faces = untilLoaded(load).then(
      () => undefined,
      () => void loading.delete(style),
    );
    loading.set(style, faces);
  }
  return faces;
}
