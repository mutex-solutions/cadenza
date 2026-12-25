// Heavy: mermaid. Loaded only when a diagram scrolls into view.
import mermaid, { type MermaidConfig } from "mermaid";

let ready = "";

/** Mermaid has one set of settings for all diagrams: each is drawn after the one before it. */
let before: Promise<unknown> = Promise.resolve();

/** Draws the source into `el`, once `clean` has dropped what would load from another server. */
export async function renderDiagram(
  el: HTMLElement,
  source: string,
  id: string,
  rules: MermaidConfig,
  clean: (drawn: ParentNode) => void,
): Promise<void> {
  const drawing = before.then(() => {
    const settings: MermaidConfig = { ...rules, startOnLoad: false, securityLevel: "strict" };
    const key = JSON.stringify(settings);
    if (ready !== key) mermaid.initialize(settings);
    ready = key;
    return mermaid.render(id, source);
  });
  before = drawing.catch(() => undefined);
  const { svg } = await drawing;
  // securityLevel "strict" makes mermaid sanitize its SVG output; labels can still point at other servers. A template
  // loads nothing, so `clean` drops those before the finished diagram is shown. While mermaid draws, its own element is
  // on the page not yet cleaned: there the rules refuse tags that load, the addresses in the source are broken
  // (blocks/diagramSource.ts), and the page's policy blocks other servers.
  const { content } = Object.assign(el.ownerDocument.createElement("template"), { innerHTML: svg });
  clean(content);
  el.replaceChildren(content);
}
