/** The only things an agent's webpage may use: inline code and styles, and data/blob media. No network. */
export const WEBPAGE_CSP =
  "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; font-src data:";

/**
 * Puts the CSP meta tag first in the page's <head>, adding <head> when the
 * page has none. The page is parsed with DOMParser first, so a quoted
 * attribute containing "><script>" or a comment cannot move the tag out of
 * the head or into an attribute. A second CSP in the page can only tighten
 * the rules, never loosen them.
 */
export function sandboxSrcdoc(html: string): string {
  const doc = new DOMParser().parseFromString(html, "text/html");
  const meta = doc.createElement("meta");
  meta.setAttribute("http-equiv", "Content-Security-Policy");
  meta.setAttribute("content", WEBPAGE_CSP);
  const head = doc.head;
  head.insertBefore(meta, head.firstChild);
  const doctype = doc.doctype ? "<!DOCTYPE html>" : "";
  return doctype + doc.documentElement.outerHTML;
}
