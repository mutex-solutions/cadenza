import { describe, expect, it, vi } from "vitest";
import { LOOKS, putOn } from "./test/looks.ts";
import { contrast } from "./theme-colors.ts";

const finalize = vi.fn();
const embed = vi.fn(async () => ({ finalize }));
vi.mock("vega-embed", () => ({ default: embed }));
const formats = vi.fn();
vi.mock("vega", () => ({ loader: () => ({ load: null, sanitize: null }), formats }));
// It counts inside Vega; chart-rows.test.ts draws with the real one.
vi.mock("./lazy/chart-rows.ts", () => ({ madeTooMany: () => false }));

const sized = { width: "container", autosize: { type: "fit-x", contains: "padding" }, height: 180 };

describe("lazy chart module", () => {
  it("draws without eval (ast: true), as SVG, with no actions, no network and the page's background", async () => {
    const { renderChart } = await import("./lazy/chart.ts");
    const el = document.createElement("div");
    await renderChart(el, { mark: "bar" }, () => ({ background: "transparent" }));
    const calls = embed.mock.calls as unknown as [HTMLElement, unknown, Record<string, unknown>][];
    const [target, passed, opts] = calls[0]!;
    expect(target).toBe(el);
    expect(passed).toEqual({ mark: "bar", ...sized });
    expect(opts).toMatchObject({ ast: true, actions: false, renderer: "svg", config: { background: "transparent" } });
    const loader = opts.loader as { load: () => Promise<unknown>; sanitize: () => Promise<unknown> };
    await expect(loader.load()).rejects.toThrow(/network/);
    await expect(loader.sanitize()).rejects.toThrow(/network/);
  });

  it("reads delimited data without eval, replacing vega's csv, tsv and dsv readers", async () => {
    vi.resetModules();
    formats.mockClear();
    await import("./lazy/chart.ts");
    const { delimitedReaders } = await import("./lazy/delimited.ts");
    expect(formats.mock.calls).toEqual([
      ["csv", delimitedReaders.csv],
      ["tsv", delimitedReaders.tsv],
      ["dsv", delimitedReaders.dsv],
    ]);
  });

  it("drops usermeta, so a spec can't override the embed options", async () => {
    const { renderChart } = await import("./lazy/chart.ts");
    embed.mockClear();
    await renderChart(document.createElement("div"), { mark: "bar", usermeta: { embedOptions: { actions: true, ast: false } } });
    const calls = embed.mock.calls as unknown as [HTMLElement, unknown, Record<string, unknown>][];
    expect(calls[0]![1]).toEqual({ mark: "bar", ...sized });
  });
});

describe("sizedToContainer", () => {
  it("fills the post's width with a moderate height when the spec sets neither", async () => {
    const { sizedToContainer } = await import("./lazy/chart.ts");
    expect(sizedToContainer({ mark: "line" })).toEqual({ mark: "line", ...sized });
  });

  it("keeps the sizes and autosize a spec sets", async () => {
    const { sizedToContainer } = await import("./lazy/chart.ts");
    expect(sizedToContainer({ mark: "bar", width: 300, height: 100 })).toEqual({ mark: "bar", width: 300, height: 100 });
    expect(sizedToContainer({ mark: "bar", autosize: "pad" })).toMatchObject({ width: "container", autosize: "pad" });
  });

  it.each(["column", "row", "facet"])("leaves the cell size to Vega-Lite for encoding.%s", async (channel) => {
    const { sizedToContainer } = await import("./lazy/chart.ts");
    const spec = { mark: "bar", encoding: { [channel]: { field: "k", type: "nominal" } } };
    expect(sizedToContainer(spec)).toBe(spec);
    expect(sizedToContainer({ ...spec, width: 45 })).toEqual({ ...spec, width: 45, height: 180 });
  });

  it("leaves Vega specs, compositions and non-objects alone", async () => {
    const { sizedToContainer } = await import("./lazy/chart.ts");
    for (const spec of [{ marks: [] }, { hconcat: [] }, { facet: {}, spec: {} }, { repeat: [] }, [1], null, "x"]) {
      expect(sizedToContainer(spec)).toBe(spec);
    }
  });

  it("draws in the theme's ink, with quiet axes in its line and muted colours (U-20)", async () => {
    const { themedConfig } = await import("./blocks/chartLook.ts");
    const el = document.createElement("div");
    el.style.setProperty("--cz-text", "#111111");
    el.style.setProperty("--cz-muted", "#666666");
    el.style.setProperty("--cz-line", "#dddddd");
    document.body.append(el);
    const c = themedConfig(el) as { mark: { color: string }; axis: { gridColor: string; labelColor: string }; background: string };
    expect(c.background).toBe("transparent");
    expect(c.mark.color).toBe("#111111");
    expect(c.axis.gridColor).toBe("#dddddd");
    expect(c.axis.labelColor).toBe("#666666");
    el.remove();
  });

  it.each(LOOKS)("tells its series apart from the page in $name", async (look) => {
    const { themedConfig } = await import("./blocks/chartLook.ts");
    const { el, done } = putOn(look);
    const c = themedConfig(el) as { range: { category: string[] }; axis: { labelColor: string }; title: { color: string } };
    for (const color of [...c.range.category, c.axis.labelColor, c.title.color])
      expect(contrast(color, look.vars.bg)).toBeGreaterThanOrEqual(4.45);
    expect(new Set(c.range.category.slice(0, 8)).size).toBe(8);
    done();
  });

  it("grows its words with the reader's text, and names its series below in a narrow place", async () => {
    const { themedConfig } = await import("./blocks/chartLook.ts");
    const el = document.createElement("div");
    document.body.append(el);
    const drawnIn = (width: number, text: string) => {
      Object.defineProperty(el, "clientWidth", { value: width, configurable: true });
      document.documentElement.style.fontSize = text;
      const c = themedConfig(el) as {
        axis: { labelFontSize: number };
        axisX: { labelAngle: number };
        legend: { labelFontSize: number; orient?: string };
      };
      return [c.axis.labelFontSize, c.legend.labelFontSize, c.legend.orient, c.axisX.labelAngle];
    };
    expect(drawnIn(700, "16px")).toEqual([11, 11, undefined, 0]);
    expect(drawnIn(350, "16px")).toEqual([11, 11, "bottom", 0]);
    expect(drawnIn(350, "22.1px")).toEqual([14, 14, "bottom", 0]);
    expect(drawnIn(700, "34px")).toEqual([22, 22, "bottom", -45]);
    document.documentElement.style.fontSize = "";
    el.remove();
  });

  it("hides the picture from a screen reader where its values are said beside it, also when it is drawn again", async () => {
    const { renderChart } = await import("./lazy/chart.ts");
    const draw = async (said: boolean) => {
      const el = document.createElement("div");
      if (said) el.dataset.said = "";
      for (let i = 0; i < 2; i++) {
        embed.mockImplementationOnce((async (box: HTMLElement) => {
          box.innerHTML = "<svg></svg><input>";
          box.setAttribute("role", "graphics-document");
          box.setAttribute("aria-label", "Vega visualization");
          return { finalize };
        }) as unknown as typeof embed);
        await renderChart(el, { mark: "bar" });
      }
      return [el.getAttribute("role"), el.getAttribute("aria-label"), el.querySelector("svg")!.getAttribute("aria-hidden")];
    };
    expect(await draw(true)).toEqual([null, null, "true"]);
    expect(await draw(false)).toEqual(["graphics-document", "Vega visualization", null]);
  });

  it("takes the old chart down when it is drawn again", async () => {
    const { renderChart } = await import("./lazy/chart.ts");
    const el = document.createElement("div");
    finalize.mockClear();
    await renderChart(el, { mark: "bar" });
    expect(finalize).not.toHaveBeenCalled();
    await renderChart(el, { mark: "bar" });
    expect(finalize).toHaveBeenCalledTimes(1);
  });
});
