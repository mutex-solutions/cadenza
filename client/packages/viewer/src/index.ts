/**
 * @packageDocumentation
 * The artifact viewer for the web app: `renderPost`, with charts and diagrams loaded on demand.
 */
import { setLazyLoaders } from "./lazy.ts";

export { commentHeadings, type HeadingButtons } from "./comment-buttons.ts";
export { frameText } from "./frameDocument.ts";
export { glide } from "./dom.ts";
export { downloadFile } from "./media.ts";
export { loadMissed, renderPost } from "./core.ts";
export { prepareMarkdownTables } from "./table-scroll.ts";
export { pagesInAddress } from "./address.ts";
export { backCloses } from "./back.ts";
export { opensPicture, opensVideo } from "./opener.ts";
export type { Marker, PostViewer } from "./core.ts";
export type { CommentsHost, Markdown, View } from "./types.ts";

// Vite splits these into their own chunks, loaded only when a chart, diagram, web page or picture scrolls into view,
// or a post has pages.
loadThrough((load) => load());

/** Has the app load chart, diagram and pages code its own way, such as again after an outage. */
export function loadThrough(app: <T>(load: () => Promise<T>) => Promise<T>): void {
  setLazyLoaders({
    chart: () => app(() => import("./lazy/chart.ts")),
    diagram: async () => {
      const { renderDiagram } = await app(() => import("./lazy/diagram.ts"));
      // Mermaid loads the code of each kind of diagram when it draws the first one.
      return { renderDiagram: (...args) => app(() => renderDiagram(...args)) };
    },
    pages: () => app(() => import("./lazy/pages.ts")),
    inpage: () => app(() => import("./lazy/inpage.ts")),
    media: () => app(() => import("./lazy/media.ts")),
  });
}

export { drawing } from "./drawing.ts";
