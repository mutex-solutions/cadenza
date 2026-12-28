// Mermaid's "strict" mode sanitizes its SVG, but a label can still carry an <img> (or an SVG <image>, or a CSS
// url()) that loads from another server: a tracking pixel in an agent's diagram. The web app's CSP blocks it; the
// phone's WebView and other embedders may not, so the renderer drops every external reference itself. data: URLs
// stay; they load nothing.

const URL_ATTRS = ["src", "href", "xlink:href", "poster", "background"];

const external = (v: string) => !/^\s*(data:|#)/i.test(v) && v.trim() !== "";

/** A CSS url() that isn't a fragment or data: reference. */
const EXTERNAL_CSS_URL = /url\(\s*(?!['"]?\s*(?:#|data:))[^)]*\)/gi;

const PAINT = ["style", "fill", "stroke", "filter", "clip-path", "mask", "marker", "marker-start", "marker-mid", "marker-end", "cursor"];

function localCss(css: string): string {
  // Check escaped names without changing a local selector's spelling.
  const plain = css
    .replace(/\/\*[^]*?(?:\*\/|$)/g, "")
    .replace(/\\(?:([a-f\d]{1,6})\s?|([^]))/gi, (_, hex: string, other: string) => (hex ? String.fromCharCode(parseInt(hex, 16)) : other));
  if (/image-set\s*\(/i.test(plain) || (plain !== css && /@import|url\s*\(\s*(?!["']?(?:#|data:))/i.test(plain))) return "";
  return css.replace(/@import[^;]*;?/gi, "").replace(EXTERNAL_CSS_URL, "none");
}

/** Removes references to anything outside the SVG itself. */
export function stripExternal(root: ParentNode): void {
  for (const el of Array.from(root.querySelectorAll("*"))) {
    // Scripts, frames and <link> never get here: mermaid's strict mode (DOMPurify) removed them.
    const tag = el.localName.toLowerCase();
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
    // A candidate list is not a single URL. Diagrams use src for embedded pictures.
    el.removeAttribute("srcset");
    for (const name of PAINT) {
      const value = el.getAttribute(name);
      if (value) el.setAttribute(name, localCss(value));
    }
    if (tag === "style" && el.textContent) el.textContent = localCss(el.textContent);
  }
}
