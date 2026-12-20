// Entry for dist/viewer-page.js: the viewer (as viewer.js) and the boot for
// a copy's page at /p/ and /s/. Charts and diagrams load from
// viewer-chart.js and viewer-diagram.js next to it, as for viewer.js.
import "./iife.ts";
import { renderPost } from "./core.ts";
import { bootPage, watchPage } from "./page.ts";

bootPage(document, renderPost);
watchPage(document, (url) => new EventSource(url, { withCredentials: true }));
