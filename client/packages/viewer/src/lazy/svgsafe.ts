// Mermaid's "strict" mode sanitizes its SVG, but a label can still carry an
// <img> (or an SVG <image>, or a CSS url()) that loads from another server:
// a tracking pixel in an agent's diagram. The web app's CSP blocks it; the
// phone's WebView and other embedders may not, so the renderer drops every
// external reference itself (QA S-9). data: URLs stay; they load nothing.

const URL_ATTRS = ["src", "href", "xlink:href", "srcset", "poster", "background"];

const external = (v: string) => !/^\s*(data:|#)/i.test(v) && v.trim() !== "";

/** A CSS url() that isn't a fragment or data: reference. */
const EXTERNAL_CSS_URL = /url\(\s*(?!['"]?\s*(?:#|data:))[^)]*\)/gi;

/** Removes references to anything outside the SVG itself. */
export function stripExternal(root: Element): void {
  for (const el of Array.from(root.querySelectorAll("*"))) {
    const tag = el.localName.toLowerCase();
    if (tag === "script" || tag === "iframe" || tag === "object" || tag === "embed" || tag === "link") {
      el.remove();
      continue;
    }
    for (const name of URL_ATTRS) {
      const v = el.getAttribute(name);
      if (v !== null && external(v)) {
        if (tag === "img" || tag === "image") {
          el.remove();
          break;
        }
        el.removeAttribute(name);
      }
    }
    const style = el.getAttribute("style");
    if (style) el.setAttribute("style", style.replace(EXTERNAL_CSS_URL, "none"));
    if (tag === "style" && el.textContent) {
      el.textContent = el.textContent.replace(/@import[^;]*;?/gi, "").replace(EXTERNAL_CSS_URL, "none");
    }
  }
}
