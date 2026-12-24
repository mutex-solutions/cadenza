/**
 * @packageDocumentation
 * The artifact viewer for the web app: `renderPost`, with charts and diagrams loaded on demand.
 */
import { setLazyLoaders } from "./lazy.ts";

export { downloadFile } from "./media.ts";
export { renderPost } from "./core.ts";
export { prepareMarkdownTables } from "./table-scroll.ts";
export type { Marker, PostViewer } from "./core.ts";

// Vite splits these into their own chunks, loaded only when a chart or diagram scrolls into view.
loadThrough((load) => load());

/** Has the app load chart and diagram code its own way, such as again after an outage. */
export function loadThrough(app: <T>(load: () => Promise<T>) => Promise<T>): void {
  setLazyLoaders({
    chart: () => app(() => import("./lazy/chart.ts")),
    diagram: async () => {
      const { renderDiagram } = await app(() => import("./lazy/diagram.ts"));
      // Mermaid loads the code of each kind of diagram when it draws the first one.
      return { renderDiagram: (...args) => app(() => renderDiagram(...args)) };
    },
  });
}
