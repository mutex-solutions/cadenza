// Heavy: mermaid. Loaded only when a diagram scrolls into view.
import mermaid, { type MermaidConfig } from "mermaid";
import type { CleanDiagram } from "../types.ts";

let ready = "";

/** Mermaid has one set of settings for all diagrams: each is drawn after the one before it. */
let before: Promise<unknown> = Promise.resolve();

/**
 * Draws the source into `el`, once `clean` has dropped what would load from another server. It can also ask mermaid what
 * is in the source (blocks/diagramWords.ts): the next diagram waits for that.
 */
export function renderDiagram(el: HTMLElement, source: string, id: string, rules: MermaidConfig, clean: CleanDiagram): Promise<void> {
  const drawing = before.then(async () => {
    const settings: MermaidConfig = { ...rules, startOnLoad: false, securityLevel: "strict" };
    const key = JSON.stringify(settings);
    if (ready !== key) mermaid.initialize(settings);
    ready = key;
    const { svg } = await mermaid.render(id, source);
    // securityLevel "strict" makes mermaid sanitize its SVG output; labels can still point at other servers. A template
    // loads nothing, so `clean` drops those before the finished diagram is shown. While mermaid draws, its own element is
    // on the page not yet cleaned: there the rules refuse tags that load, the addresses in the source are broken
    // (blocks/diagramSource.ts), and the page's policy blocks other servers.
    const { content } = Object.assign(el.ownerDocument.createElement("template"), { innerHTML: svg });
    await clean(content, mermaid.mermaidAPI);
    el.replaceChildren(content);
  });
  before = drawing.catch(() => undefined);
  return drawing;
}
