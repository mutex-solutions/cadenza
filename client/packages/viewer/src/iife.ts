// Entry for dist/viewer.js (global CadenzaViewer) in the Android WebView. Charts, diagrams, pages and web pages load
// from viewer-chart.js, viewer-diagram.js, viewer-pages.js and viewer-inpage.js next to it, and opened pictures from
// viewer-media.js, only when needed.
import { drawing } from "./drawing.ts";
import { commentHeadings } from "./comment-buttons.ts";
import * as api from "./core.ts";
import { opensPicture } from "./opener.ts";
import { fetchText } from "./read-text.ts";
import { prepareMarkdownTables } from "./table-scroll.ts";
import type { ChartModule, DiagramModule, InPageModule, MediaModule, PagesModule } from "./types.ts";

type Lazy = { chart?: ChartModule; diagram?: DiagramModule; pages?: PagesModule; inpage?: InPageModule; media?: MediaModule };
const w = window as unknown as { CadenzaViewer?: unknown; CadenzaViewerLazy?: Lazy };

const script = document.currentScript as HTMLScriptElement | null;
// The phone gives a kept copy of this script inline, with no address of its own: the rest is still on the server.
const base = script?.src || new URL("/viewer/", document.baseURI).href;

function load<K extends keyof Lazy>(name: K): Promise<NonNullable<Lazy[K]>> {
  const have = w.CadenzaViewerLazy?.[name];
  if (have) return Promise.resolve(have as NonNullable<Lazy[K]>);
  return new Promise((resolve, reject) => {
    const s = document.createElement("script");
    s.src = new URL(`viewer-${name}.js`, base).href;
    s.async = true;
    s.onload = () => {
      const m = w.CadenzaViewerLazy?.[name];
      if (m) resolve(m as NonNullable<Lazy[K]>);
      else reject(new Error(`viewer-${name}.js did not load`));
    };
    s.onerror = () => {
      s.remove();
      reject(new Error(`viewer-${name}.js did not load`));
    };
    document.head.appendChild(s);
  });
}

api.setLazyLoaders({
  chart: () => load("chart"),
  diagram: () => load("diagram"),
  pages: () => load("pages"),
  inpage: () => load("inpage"),
  media: () => load("media"),
});

w.CadenzaViewer = {
  renderPost: api.renderPost,
  renderAttachment: api.renderAttachment,
  prepareMarkdownTables,
  commentHeadings,
  fetchText,
  drawing,
  opensPicture,
  injectStyles: api.injectStyles,
  sandboxSrcdoc: api.sandboxSrcdoc,
  WEBPAGE_CSP: api.WEBPAGE_CSP,
  setLazyLoaders: api.setLazyLoaders,
  drawMissed: api.drawMissed,
  loadMissed: api.loadMissed,
  VERSION: api.VERSION,
  /** Takes the longest numbers as they were written; the phone gives a viewer without this plain ones (hostParts.ts). */
  writtenNumbers: true,
};
