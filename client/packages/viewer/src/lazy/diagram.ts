// Heavy: mermaid. Loaded only when a diagram scrolls into view.
import mermaid from "mermaid";
import { stripExternal } from "./svgsafe.ts";

let ready = false;

export async function renderDiagram(el: HTMLElement, source: string, id: string): Promise<void> {
  if (!ready) {
    const dark = el.ownerDocument.defaultView?.matchMedia?.("(prefers-color-scheme: dark)").matches ?? false;
    mermaid.initialize({ startOnLoad: false, securityLevel: "strict", theme: dark ? "dark" : "default" });
    ready = true;
  }
  const { svg } = await mermaid.render(id, source);
  // securityLevel "strict" makes mermaid sanitize its SVG output; labels can still point at other servers. A template
  // loads nothing, so stripExternal drops those before the finished diagram is shown. While mermaid draws, its own
  // element is on the page uncleaned: there only the page's policy blocks other servers.
  const { content } = Object.assign(el.ownerDocument.createElement("template"), { innerHTML: svg });
  stripExternal(content);
  el.replaceChildren(content);
}
