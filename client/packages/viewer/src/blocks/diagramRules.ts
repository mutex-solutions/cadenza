/**
 * What Cadenza adds to mermaid. It lives here, in the small viewer, because the phone's mermaid file is at its size
 * limit.
 */
import type { MermaidConfig } from "mermaid";
import { diagramLook } from "./diagramColors.ts";

/** A diagram shrinks to this part of its drawn size and scrolls from there, so its words stay readable. */
const SMALLEST = 0.6;

/** What a label can load something with: refused before mermaid puts the label in the page. */
const LOADING_TAGS = ["img", "image", "picture", "source", "video", "audio", "input", "svg"];

/** @internal Exported for its tests. */
export const DIAGRAM_RULES: MermaidConfig = {
  // The block shows the source itself; mermaid's own error picture would land at the end of the page.
  suppressErrorRendering: true,
  dompurifyConfig: { FORBID_TAGS: ["style", ...LOADING_TAGS] },
  // Mermaid's own list, and the labels' rules: a diagram can't change these.
  secure: ["secure", "securityLevel", "startOnLoad", "maxTextSize", "suppressErrorRendering", "maxEdges", "dompurifyConfig"],
};

export function keepReadable(canvas: HTMLElement): void {
  const drawn = canvas.querySelector("svg");
  const width = Number(drawn?.getAttribute("viewBox")?.split(/[\s,]+/)[2]);
  if (drawn && width > 0) drawn.style.minWidth = `${Math.round(width * SMALLEST)}px`;
}

/**
 * The rules with the look around `el`, read anew each time mermaid takes them: the phone draws a diagram again with
 * what it was given the first time.
 */
export function rulesFor(el: HTMLElement, source: string): MermaidConfig {
  let look: MermaidConfig = {};
  return {
    ...DIAGRAM_RULES,
    // First of the look's names, so it reads the look for the others.
    get theme() {
      look = diagramLook(el, source);
      return look.theme;
    },
    get themeVariables() {
      return look.themeVariables;
    },
    get themeCSS() {
      return look.themeCSS;
    },
    get fontFamily() {
      return look.fontFamily;
    },
  };
}
