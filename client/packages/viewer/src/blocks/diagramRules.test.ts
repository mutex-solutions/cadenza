import { afterEach, describe, expect, it } from "vitest";
import { LOOKS, putOn } from "../test/looks.ts";
import { fitDiagram } from "./diagramRules.ts";

const FOREST = '%%{init: {"theme": "forest"}}%%\ngraph TD; A-->B';

/** A finished drawing, fitted for a page in Nord dark. */
function fitted(svg: string, source = "graph TD; A-->B"): SVGSVGElement {
  const { el, done } = putOn(LOOKS.find((l) => l.name === "Nord, dark")!);
  const { content } = Object.assign(document.createElement("template"), { innerHTML: svg });
  fitDiagram(content, el, source);
  done();
  return content.querySelector("svg")!;
}
const plan = (width: number, dates: number[]) =>
  `<svg viewBox="0 0 ${width} 200" aria-roledescription="gantt"><g class="grid">${dates
    .map((x) => `<g class="tick" transform="translate(${x},0)"><line></line><text>2026-01-01</text></g>`)
    .join("")}</g></svg>`;

describe("a finished diagram", () => {
  afterEach(() => (document.documentElement.style.fontSize = ""));

  it("keeps the first style and plain labels without form controls", () => {
    const canvas = document.createElement("div");
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    canvas.append(svg);
    for (const color of ["blue", "green"]) {
      const style = document.createElementNS(svg.namespaceURI, "style");
      style.textContent = `text{fill:${color}}`;
      svg.append(style);
    }
    const label = document.createElementNS(svg.namespaceURI, "foreignObject");
    label.innerHTML = "<span>Plan</span><form><input></form><button>OK</button><select></select><textarea></textarea>";
    svg.append(label);
    fitDiagram(canvas, canvas, "graph TD; A-->B");
    expect([...svg.querySelectorAll("style")].map((s) => s.textContent)).toEqual(["text{fill:blue}"]);
    expect(svg.querySelector("form,input,button,select,textarea")).toBeNull();
    expect(svg.querySelector("span")?.textContent).toBe("Plan");
  });

  it("shrinks to a size its words can be read at, and grows with the reader's text", () => {
    const flow = '<svg viewBox="0 0 500 200" style="max-width: 500px"></svg>';
    expect([fitted(flow).style.minWidth, fitted(flow).style.maxWidth]).toEqual(["300px", "500px"]);
    document.documentElement.style.fontSize = "34px";
    expect([fitted(flow).style.minWidth, fitted(flow).style.maxWidth]).toEqual(["600px", "1000px"]);
  });

  it("keeps a plan's small words at their size", () => {
    expect(fitted(plan(560, [0])).style.minWidth).toBe("560px");
    expect(fitted(plan(900, [0])).style.minWidth).toBe("560px");
  });

  it("shows as many of a plan's dates as fit, and every line of its grid", () => {
    const svg = fitted(plan(560, [0, 13, 26, 70, 140]));
    expect([...svg.querySelectorAll(".tick")].map((t) => Boolean(t.querySelector("text")))).toEqual([true, false, false, true, true]);
    expect(svg.querySelectorAll("line")).toHaveLength(5);
  });

  it("stands on the page its own theme was made for", () => {
    expect(fitted("<svg></svg>", FOREST).style.background).toMatch(/#ffffff|rgb\(255, 255, 255\)/);
    expect(fitted("<svg></svg>").style.background).toBe("");
  });
});
