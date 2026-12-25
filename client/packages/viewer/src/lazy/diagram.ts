// Heavy: mermaid. Loaded only when a diagram scrolls into view.
import mermaid, { type MermaidConfig } from "mermaid";

let ready = false;

/** Draws the source into `el`, once `clean` has dropped what would load from another server. */
export async function renderDiagram(
  el: HTMLElement,
  source: string,
  id: string,
  rules: MermaidConfig,
  clean: (drawn: ParentNode) => void,
): Promise<void> {
  if (!ready) {
    const dark = el.ownerDocument.defaultView?.matchMedia?.("(prefers-color-scheme: dark)").matches ?? false;
    mermaid.initialize({ ...rules, startOnLoad: false, securityLevel: "strict", theme: dark ? "dark" : "default" });
    ready = true;
  }
  const { svg } = await mermaid.render(id, source);
  // securityLevel "strict" makes mermaid sanitize its SVG output; labels can still point at other servers. A template
  // loads nothing, so `clean` drops those before the finished diagram is shown. While mermaid draws, its own element is
  // on the page not yet cleaned: there the rules refuse tags that load, the addresses in the source are broken
  // (blocks/diagramSource.ts), and the page's policy blocks other servers.
  const { content } = Object.assign(el.ownerDocument.createElement("template"), { innerHTML: svg });
  clean(content);
  el.replaceChildren(content);
}
