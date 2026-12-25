import { describe, expect, it, vi } from "vitest";
import { DIAGRAM_RULES } from "../blocks/diagramRules.ts";
import { stripExternal } from "../blocks/svgsafe.ts";
import { renderDiagram } from "./diagram.ts";

const SVG = `<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><div><img src="https://evil.test/pixel.png">Label</div></foreignObject><image href="https://evil.test/i.png"></image></svg>`;

vi.mock("mermaid", () => ({ default: { initialize: vi.fn(), render: vi.fn(async () => ({ svg: SVG })) } }));

describe("renderDiagram", () => {
  it("shows the finished diagram only after its references to other servers are gone", async () => {
    const el = document.createElement("div");
    document.body.append(el);
    const added: string[] = [];
    const setHtml = vi.fn();
    Object.defineProperty(el, "innerHTML", { set: setHtml, get: () => el.outerHTML, configurable: true });
    const replace = el.replaceChildren.bind(el);
    el.replaceChildren = (...nodes: (Node | string)[]) => {
      for (const n of nodes) added.push(typeof n === "string" ? n : new XMLSerializer().serializeToString(n));
      replace(...nodes);
    };
    await renderDiagram(el, "graph TD; A-->B", "d1", DIAGRAM_RULES, stripExternal);
    expect(setHtml).not.toHaveBeenCalled();
    expect(added.join("")).toContain("Label");
    expect(added.join("")).not.toContain("evil.test");
    expect(el.querySelector("svg")).not.toBeNull();
    expect(el.outerHTML).not.toContain("evil.test");
  });
});
