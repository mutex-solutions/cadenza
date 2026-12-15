/**
 * @packageDocumentation
 * The artifact viewer for the web app: `renderPost`, with charts and diagrams
 * loaded on demand.
 */
import { setLazyLoaders } from "./lazy.ts";

export { renderPost } from "./core.ts";
export type { Marker, PostViewer } from "./core.ts";

// On the web, Vite splits these into their own chunks, loaded only when a
// chart or diagram scrolls into view.
setLazyLoaders({
  chart: () => import("./lazy/chart.ts"),
  diagram: () => import("./lazy/diagram.ts"),
});
