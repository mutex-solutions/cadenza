// Entry for dist/viewer-page.js: viewer.js plus the boot for a copy's page at /p/ and /s/.
import "./iife.ts";
import { renderPost } from "./core.ts";
import { bootPage, rememberPage, watchPage } from "./page.ts";

bootPage(document, renderPost);
watchPage(document, (url) => new EventSource(url, { withCredentials: true }));
try {
  rememberPage(document, location.href, localStorage);
} catch {
  // localStorage itself can throw when storage is blocked.
}
