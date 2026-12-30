import { beforeEach, describe, expect, it, vi } from "vitest";
import { drawMissed, renderAttachment, renderPost, setLazyLoaders } from "./core.ts";
import { slotAttachment } from "./test/fixtures.ts";
import { FakeIO, flush, installIO, options } from "./test/setup.ts";

const spec = { mark: "bar", data: { values: [{ x: "a", y: 1 }] } };

beforeEach(() => installIO(false));

const settle = async () => {
  for (let i = 0; i < 4; i++) await flush();
};
/** A diagram on the page that says which color it was drawn in. */
async function onPage(followsLook: boolean) {
  document.documentElement.style.setProperty("--cz-text", "rgb(17, 17, 17)");
  const drawn: string[] = [];
  const renderDiagram = vi.fn(async (el: HTMLElement, _source: string, id: string) => {
    drawn.push(getComputedStyle(el).color);
    el.innerHTML = `<svg id="${id}"></svg>`;
  });
  setLazyLoaders({ chart: vi.fn(), diagram: async () => ({ renderDiagram }) } as never);
  const box = document.createElement("div");
  document.body.append(box);
  const viewer = renderPost(box, [slotAttachment("diagram", { mermaid: "graph TD; A-->B" })], options({ followsLook }));
  FakeIO.fireAll();
  await settle();
  return { drawn, box, viewer };
}
const wear = (color: string) => document.documentElement.style.setProperty("--cz-text", color);

describe("another look while the artifact is open", () => {
  it("draws a diagram again once it is on the screen, and only when its look changed", async () => {
    const { drawn, box, viewer } = await onPage(true);
    expect(drawn).toEqual(["rgb(17, 17, 17)"]);
    const first = box.querySelector("svg")!.id;
    document.documentElement.setAttribute("data-other", "1");
    wear("rgb(34, 34, 34)");
    await settle();
    expect(drawn).toHaveLength(1); // not on the screen yet
    wear("rgb(51, 51, 51)");
    await settle();
    FakeIO.fireAll();
    await settle();
    expect(drawn).toEqual(["rgb(17, 17, 17)", "rgb(51, 51, 51)"]);
    expect(box.querySelector("svg")!.id).not.toBe(first);
    expect(box.querySelector<HTMLElement>(".cz-diagram-canvas")!.style.minHeight).toBe("");
    viewer.destroy();
    wear("rgb(68, 68, 68)");
    await settle();
    FakeIO.fireAll();
    await settle();
    expect(drawn).toHaveLength(2);
    document.documentElement.removeAttribute("data-other");
    box.remove();
  });

  it("draws it again when the reader changes the size of the text", async () => {
    const { drawn, box, viewer } = await onPage(true);
    document.documentElement.style.fontSize = "34px";
    await settle();
    FakeIO.fireAll();
    await settle();
    expect(drawn).toHaveLength(2);
    document.documentElement.style.fontSize = "";
    viewer.destroy();
    box.remove();
  });

  it("leaves it to a host that draws again itself", async () => {
    const { drawn, box, viewer } = await onPage(false);
    wear("rgb(34, 34, 34)");
    await settle();
    FakeIO.fireAll();
    await settle();
    expect(drawn).toEqual(["rgb(17, 17, 17)"]);
    viewer.destroy();
    box.remove();
  });
});

describe("lazy charts and diagrams", () => {
  it("loads the chart code only when the chart scrolls into view, once", async () => {
    const renderChart = vi.fn(async (el: HTMLElement, _spec: unknown) => {
      el.innerHTML = "<svg></svg>";
    });
    const chart = vi.fn(async () => ({ renderChart }));
    const diagram = vi.fn(async () => ({ renderDiagram: vi.fn(async () => undefined) }));
    setLazyLoaders({ chart, diagram });
    const a = renderAttachment(slotAttachment("chart", spec), options());
    const b = renderAttachment(slotAttachment("chart", spec), options());
    await flush();
    expect(chart).not.toHaveBeenCalled();
    expect(a.querySelector("pre.cz-source")!.textContent).toContain('"mark": "bar"');
    FakeIO.fireAll();
    await flush();
    await flush();
    expect(chart).toHaveBeenCalledTimes(1);
    expect(renderChart).toHaveBeenCalledTimes(2);
    expect(renderChart.mock.calls[0]![1]).toEqual(spec);
    expect(a.querySelector("pre.cz-source")).toBeNull();
    expect(b.querySelector(".cz-chart-canvas svg")).not.toBeNull();
    expect(diagram).not.toHaveBeenCalled();
    expect(FakeIO.all.every((io) => io.disconnected)).toBe(true);
  });

  it("draws diagrams with mermaid source and a unique id", async () => {
    const renderDiagram = vi.fn(async () => undefined);
    setLazyLoaders({ chart: vi.fn(), diagram: vi.fn(async () => ({ renderDiagram })) } as never);
    renderAttachment(slotAttachment("diagram", { mermaid: "graph TD; A-->B" }), options());
    renderAttachment(slotAttachment("diagram", { mermaid: "graph TD; C-->D" }), options());
    FakeIO.fireAll();
    await flush();
    await flush();
    const calls = renderDiagram.mock.calls as unknown as [HTMLElement, string, string][];
    expect(calls.map((c) => c[1])).toEqual(["graph TD; A-->B", "graph TD; C-->D"]);
    expect(calls[0]![2]).not.toBe(calls[1]![2]);
  });

  it("keeps the source with a note when loading fails, and retries next time", async () => {
    const diagram = vi.fn(async () => Promise.reject(new Error("offline")));
    setLazyLoaders({ chart: diagram, diagram } as never);
    const el = renderAttachment(slotAttachment("diagram", { mermaid: "graph TD; A-->B" }), options());
    FakeIO.fireAll();
    await flush();
    await flush();
    expect(el.querySelector("pre.cz-source")!.textContent).toBe("graph TD; A-->B");
    expect(el.querySelector(".cz-note")!.textContent).toMatch(/Couldn't draw the diagram/);
    renderAttachment(slotAttachment("diagram", { mermaid: "x" }), options());
    FakeIO.fireAll();
    await flush();
    expect(diagram).toHaveBeenCalledTimes(2);
  });

  it("draws only what missed its code once the host says so, and leaves the rest of the post as it is", async () => {
    let refusals = 2;
    const renderDiagram = vi.fn(async (el: HTMLElement) => void (el.innerHTML = "<svg></svg>"));
    const diagram = vi.fn(async () => (refusals-- > 0 ? Promise.reject(new Error("503")) : { renderDiagram }));
    const renderChart = vi.fn(async () => Promise.reject(new Error("a wrong chart")));
    setLazyLoaders({ chart: async () => ({ renderChart }), diagram } as never);
    const box = document.createElement("div");
    const post = [slotAttachment("diagram", { mermaid: "graph TD; A-->B" }), slotAttachment("chart", spec)];
    const viewer = renderPost(box, post, options());
    const first = box.firstElementChild;
    FakeIO.fireAll();
    await settle();
    const note = () => box.querySelector(".cz-diagram .cz-note")?.textContent;
    expect(note()).toMatch(/Couldn't draw the diagram/);
    drawMissed();
    await settle();
    expect(note()).toMatch(/Couldn't draw the diagram/);
    expect(diagram).toHaveBeenCalledTimes(2);
    drawMissed();
    await settle();
    expect(note()).toBeUndefined();
    expect(box.querySelector(".cz-diagram svg")).not.toBeNull();
    expect(box.querySelector(".cz-diagram pre.cz-source")).toBeNull();
    expect(box.firstElementChild).toBe(first);
    drawMissed();
    await settle();
    expect(renderDiagram.mock.calls.filter(([el]) => box.contains(el))).toHaveLength(1);
    // Its code came: another try would fail the same way.
    expect(renderChart).toHaveBeenCalledTimes(1);
    viewer.destroy();
  });

  it("draws nothing of a post that was closed meanwhile", async () => {
    const diagram = vi.fn(async () => Promise.reject(new Error("503")));
    setLazyLoaders({ chart: diagram, diagram } as never);
    const viewer = renderPost(document.createElement("div"), [slotAttachment("diagram", { mermaid: "x" })], options());
    FakeIO.fireAll();
    await settle();
    viewer.destroy();
    drawMissed();
    await settle();
    expect(diagram).toHaveBeenCalledTimes(1);
  });

  it("loads at once when there's no IntersectionObserver", async () => {
    vi.stubGlobal("IntersectionObserver", undefined);
    (window as unknown as { IntersectionObserver: unknown }).IntersectionObserver = undefined;
    const chart = vi.fn(async () => ({ renderChart: vi.fn(async () => undefined) }));
    setLazyLoaders({ chart, diagram: chart } as never);
    renderAttachment(slotAttachment("chart", spec), options());
    await flush();
    expect(chart).toHaveBeenCalledTimes(1);
    vi.unstubAllGlobals();
  });
});
