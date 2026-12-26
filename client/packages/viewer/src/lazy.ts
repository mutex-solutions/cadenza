import type { InPageModule, LazyLoaders, MediaModule, PagesModule } from "./types.ts";

const missing = () => Promise.reject(new Error("no loader for this part of the viewer"));
let loaders: Required<LazyLoaders> = { chart: missing, diagram: missing, pages: missing, inpage: missing, media: missing };
let cache: { [K in keyof LazyLoaders]?: ReturnType<Required<LazyLoaders>[K]> } = {};

/**
 * Sets how chart, diagram and pages code is loaded (dynamic import on the web, script tags in the Android WebView).
 * A loader that is not given stays as it was: an older phone app names only charts and diagrams.
 */
export function setLazyLoaders(l: LazyLoaders): void {
  loaders = { ...loaders, ...l };
  cache = {};
}

/** Loads the chart code once; a failed load is retried next time. */
export function loadChart(): ReturnType<LazyLoaders["chart"]> {
  cache.chart ??= loaders.chart().catch((e: unknown) => {
    cache.chart = undefined;
    throw e;
  });
  return cache.chart;
}

export function loadDiagram(): ReturnType<LazyLoaders["diagram"]> {
  cache.diagram ??= loaders.diagram().catch((e: unknown) => {
    cache.diagram = undefined;
    throw e;
  });
  return cache.diagram;
}

/** Loads the code that shows a post as pages, once. */
export function loadPages(): Promise<PagesModule> {
  cache.pages ??= loaders.pages().catch((e: unknown) => {
    cache.pages = undefined;
    throw e;
  });
  return cache.pages;
}

/** Loads the code that draws a web page in the page, once. */
export function loadInPage(): Promise<InPageModule> {
  cache.inpage ??= loaders.inpage().catch((e: unknown) => {
    cache.inpage = undefined;
    throw e;
  });
  return cache.inpage;
}

/** Loads the code that shows a picture or video over the page, once. */
export function loadMedia(): Promise<MediaModule> {
  cache.media ??= loaders.media().catch((e: unknown) => {
    cache.media = undefined;
    throw e;
  });
  return cache.media;
}
