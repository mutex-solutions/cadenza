// Entry for dist/viewer-page.js: viewer.js plus the boot for a copy's page at /p/ and /s/.
import "./iife.ts";
import { renderPost } from "./core.ts";
import { bootPage, watchPage } from "./page.ts";

bootPage(document, renderPost);
watchPage(document, (url) => new EventSource(url, { withCredentials: true }));
