import { describe, expect, it, vi } from "vitest";
import { DIAGRAM_RULES, rulesFor } from "../blocks/diagramRules.ts";
import { stripExternal } from "../blocks/svgsafe.ts";
import mermaid from "mermaid";
import { renderDiagram } from "./diagram.ts";

const SVG = `<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><div><img src="https://evil.test/pixel.png">Label</div></foreignObject><image href="https://evil.test/i.png"></image></svg>`;

vi.mock("mermaid", () => ({
  default: { initialize: vi.fn(), render: vi.fn(async () => ({ svg: SVG })), mermaidAPI: { reads: "a source" } },
}));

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

  it("is drawn in the colors and font of the screen around it, whatever the device prefers, and anew when they change", async () => {
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    const page = document.createElement("div");
    page.style.cssText =
      '--cz-text: #ECEFF4; --cz-accent: #88C0D0; background-color: rgb(36, 41, 51); font-family: "Geist Variable", sans-serif';
    const el = document.createElement("div");
    page.append(el);
    document.body.append(page);
    const rules = rulesFor(el, "graph TD; A-->B");
    await renderDiagram(el, "graph TD; A-->B", "d2", rules, stripExternal);
    expect(vi.mocked(mermaid.initialize)).toHaveBeenLastCalledWith(
      expect.objectContaining({
        securityLevel: "strict",
        dompurifyConfig: DIAGRAM_RULES.dompurifyConfig,
        theme: "base",
        fontFamily: '"Geist Variable", sans-serif',
        themeVariables: expect.objectContaining({ darkMode: true, background: "#242933", textColor: "#eceff4" }) as unknown,
      }),
    );
    // Another theme: the phone draws again with the very same arguments.
    page.style.cssText = "--cz-text: #073642; --cz-accent: #1F75B3; background-color: rgb(238, 232, 213)";
    await renderDiagram(el, "graph TD; A-->B", "d2", rules, stripExternal);
    const last = vi.mocked(mermaid.initialize).mock.lastCall![0];
    expect(last.themeVariables).toMatchObject({ darkMode: false, background: "#eee8d5", textColor: "#073642" });
    vi.unstubAllGlobals();
    page.remove();
  });

  it("shows the diagram once its words are ready, which it gives mermaid's reader for", async () => {
    const el = document.createElement("div");
    let ready = () => {};
    const clean = vi.fn(() => new Promise<void>((resolve) => (ready = resolve)));
    const drawing = renderDiagram(el, "graph TD; A-->B", "d3", DIAGRAM_RULES, clean);
    await vi.waitFor(() => expect(clean).toHaveBeenCalledWith(expect.anything(), mermaid.mermaidAPI));
    expect(el.childNodes).toHaveLength(0);
    ready();
    await drawing;
    expect(el.querySelector("svg")).not.toBeNull();
  });

  it("draws one after the other, each with its own settings", async () => {
    const steps: string[] = [];
    vi.mocked(mermaid.initialize).mockImplementation((c) => void steps.push(`set ${c.theme}`));
    vi.mocked(mermaid.render).mockImplementation(async (id) => {
      steps.push(`draw ${id}`);
      await Promise.resolve();
      steps.push(`drawn ${id}`);
      if (id === "bad") throw new Error("not a diagram");
      return { svg: SVG, diagramType: "flowchart" };
    });
    const draw = (id: string, theme: "forest" | "neutral") =>
      renderDiagram(document.createElement("div"), "", id, { ...DIAGRAM_RULES, theme }, stripExternal);
    const [bad, good] = await Promise.allSettled([draw("bad", "forest"), draw("good", "neutral")]);
    expect([bad.status, good.status]).toEqual(["rejected", "fulfilled"]);
    expect(steps).toEqual(["set forest", "draw bad", "drawn bad", "set neutral", "draw good", "drawn good"]);
  });
});
