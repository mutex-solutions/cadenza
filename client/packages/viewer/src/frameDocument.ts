// Connection hints are not resource loads, so the frame policy alone cannot turn them off.
export function frameDocument(html: string, still: boolean): Document {
  const doc = new DOMParser().parseFromString(html, "text/html");
  clean(doc, still, 0);
  return doc;
}

function clean(doc: Document, still: boolean, depth: number): void {
  const roots: ParentNode[] = [doc];
  for (const root of roots) {
    // A template has its own tree, even when it will become part of a shadow root.
    for (const t of root.querySelectorAll<HTMLTemplateElement>("template")) if (t.content) roots.push(t.content);
    for (const el of root.querySelectorAll(still ? "meta,base,link,noscript" : "noscript,link")) {
      if (still || el.localName === "noscript" || /preconnect|dns-prefetch/i.test(el.getAttribute("rel") ?? "")) el.remove();
    }
    for (const frame of root.querySelectorAll("iframe[srcdoc]")) {
      // Bound repeated parsing for deeply nested frame documents.
      if (depth >= 32) {
        frame.removeAttribute("srcdoc");
        continue;
      }
      const nested = new DOMParser().parseFromString(frame.getAttribute("srcdoc") ?? "", "text/html");
      clean(nested, still, depth + 1);
      frame.setAttribute("srcdoc", (nested.doctype ? "<!DOCTYPE html>" : "") + nested.documentElement.outerHTML);
    }
  }
}
