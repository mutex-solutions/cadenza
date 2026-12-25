// Heavy: mermaid. Loaded only when a diagram scrolls into view.
import mermaid, { type MermaidConfig } from "mermaid";

let ready = "";

const light = (color: string) => {
  const [r, g, b] = (color.match(/[\d.]+/g) ?? []).map(Number);
  return r === undefined || g === undefined || b === undefined ? -1 : 0.2126 * r + 0.7152 * g + 0.0722 * b;
};

/** @internal Exported for its tests. */
export function lookOf(el: HTMLElement): { dark: boolean; font: string; key: string } {
  const view = el.ownerDocument.defaultView;
  const css = view?.getComputedStyle?.(el);
  const [text, back] = [light(css?.color ?? ""), light(backOf(el))];
  // Text lighter than what it stands on is a dark screen; where that can't be read, the device says.
  const dark = text >= 0 && back >= 0 ? text > back : (view?.matchMedia?.("(prefers-color-scheme: dark)").matches ?? false);
  const font = (css?.fontFamily ?? "").replace(/[^A-Za-z0-9 ,'"_.-]/g, "") || "system-ui, sans-serif";
  return { dark, font, key: `${dark}|${font}` };
}

/** The first background behind an element that is not see-through. */
function backOf(el: HTMLElement): string {
  const view = el.ownerDocument.defaultView;
  for (let at: HTMLElement | null = el; at; at = at.parentElement) {
    const color = view?.getComputedStyle?.(at).backgroundColor ?? "";
    const n = (color.match(/[\d.]+/g) ?? []).map(Number);
    if (n.length >= 3 && (n[3] ?? 1) > 0.5) return color;
  }
  return "";
}

/** Draws the source into `el`, once `clean` has dropped what would load from another server. */
export async function renderDiagram(
  el: HTMLElement,
  source: string,
  id: string,
  rules: MermaidConfig,
  clean: (drawn: ParentNode) => void,
): Promise<void> {
  // Light or dark and the font are the reader's, as the screen around the diagram has them, not the device's.
  const look = lookOf(el);
  if (ready !== look.key) {
    mermaid.initialize({
      ...rules,
      startOnLoad: false,
      securityLevel: "strict",
      theme: look.dark ? "dark" : "default",
      fontFamily: look.font,
    });
    ready = look.key;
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
