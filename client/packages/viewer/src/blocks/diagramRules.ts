/**
 * What Cadenza adds to mermaid. It lives here, in the small viewer, because the phone's mermaid file is at its size
 * limit.
 */
import type { MermaidConfig } from "mermaid";
import { textScale } from "../theme-colors.ts";
import { diagramLook, plateFor } from "./diagramColors.ts";

/** A diagram shrinks to this part of its drawn size and scrolls from there, so its words stay readable. */
const SMALLEST = 0.6;

/** In px: a plan over time is drawn as wide as its place, and no narrower than this: its words are small already. */
const PLAN_WIDTH = 560;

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

/** Leaves out the dates of a plan that would run into the one before. */
function thinDates(svg: SVGSVGElement): void {
  for (const axis of svg.querySelectorAll(".grid")) {
    let free = -Infinity;
    for (const tick of axis.querySelectorAll(".tick")) {
      const at = Number(/translate\(([-\d.]+)/.exec(tick.getAttribute("transform") ?? "")?.[1]);
      const words = tick.querySelector("text");
      // Not on the page yet, so not measured: a digit of these 10 px words is about 6 px wide.
      const half = ((words?.textContent?.length ?? 0) * 6) / 2;
      if (at - half < free) words?.remove();
      else free = at + half + 6;
    }
  }
}

/** Makes a finished diagram fit its place, before it is shown in `canvas`: its size, its dates, what is behind it. */
export function fitDiagram(drawn: ParentNode, canvas: HTMLElement, source: string): void {
  // Mermaid puts its stylesheet first. Labels are text, not forms.
  for (const el of drawn.querySelectorAll("form,input,button,select,textarea,fieldset,label,legend,datalist,optgroup,option,output"))
    el.remove();
  drawn.querySelectorAll("style").forEach((style, i) => {
    if (i) style.remove();
  });
  const svg = drawn.querySelector("svg");
  if (!svg) return;
  const width = Number(svg.getAttribute("viewBox")?.split(/[\s,]+/)[2]);
  const plan = svg.getAttribute("aria-roledescription") === "gantt";
  const scale = textScale(canvas);
  if (width > 0) {
    svg.style.minWidth = `${Math.round((plan ? Math.min(width, PLAN_WIDTH) : width * SMALLEST) * scale)}px`;
    if (scale > 1 && svg.style.maxWidth) svg.style.maxWidth = `${Math.round(width * scale)}px`;
  }
  if (plan) thinDates(svg);
  const plate = plateFor(canvas, source);
  if (plate) Object.assign(svg.style, { background: plate, borderRadius: "6px" });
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
    get gantt() {
      return { useWidth: Math.max(PLAN_WIDTH, Math.floor(el.clientWidth / textScale(el))) };
    },
  };
}
