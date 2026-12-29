// Connection hints and a refresh are not resource loads, so the frame policy alone cannot turn them off.

/** How often a page is cleaned before it counts as one that can't be shown. */
const ROUNDS = 6;
const DOCTYPE = "<!DOCTYPE html>";

/**
 * The text for a page's frame. Written out and read again, HTML can become other elements than it was: so the finished
 * text is read as the frame will read it, and cleaned until a reading finds nothing to take out. Undefined when that has
 * no end. `write` makes the text of the document and puts `own` elements of the host first in its head.
 */
export function frameText(html: string, still: boolean, own: number, write: (doc: Document) => string): string | undefined {
  const page = parse(html);
  clean(page, still, 0);
  let text = write(page);
  for (let round = 0; round < ROUNDS; round++) {
    const other = readings(text).find((doc) => {
      for (let n = 0; n < own; n++) doc.head?.firstElementChild?.remove();
      return clean(doc, still, 0);
    });
    if (!other) return text;
    text = write(other);
  }
  return undefined;
}

const parse = (html: string) => new DOMParser().parseFromString(html, "text/html");

/** A page without a doctype is read by other rules where it is written into an empty frame than in a srcdoc. */
const readings = (text: string) => (/^<!doctype/i.test(text) ? [text] : [text, DOCTYPE + text]).map(parse);

/** Takes out what the frame must not have; whether there was any. */
function clean(doc: Document, still: boolean, depth: number): boolean {
  let found = false;
  const roots: ParentNode[] = [doc];
  for (const root of roots) {
    // A template has its own tree, even when it will become part of a shadow root.
    for (const t of root.querySelectorAll<HTMLTemplateElement>("template")) if (t.content) roots.push(t.content);
    // A frameset takes the place of all that was read before it, which the frame has acted on by then. It shows nothing here.
    for (const el of root.querySelectorAll(still ? "meta,base,link,noscript,frameset" : "noscript,link,meta,frameset")) {
      if (!still && el.localName === "link" && !/preconnect|dns-prefetch/i.test(el.getAttribute("rel") ?? "")) continue;
      if (!still && el.localName === "meta" && !/refresh/i.test(el.getAttribute("http-equiv") ?? "")) continue;
      el.remove();
      found = true;
    }
    for (const frame of root.querySelectorAll("iframe[srcdoc]")) {
      // Bound repeated parsing for deeply nested frame documents.
      if (depth >= 32) {
        frame.removeAttribute("srcdoc");
        found = true;
        continue;
      }
      const nested = parse(DOCTYPE + (frame.getAttribute("srcdoc") ?? ""));
      if (!clean(nested, still, depth + 1)) continue;
      frame.setAttribute("srcdoc", DOCTYPE + nested.documentElement.outerHTML);
      found = true;
    }
  }
  return found;
}
