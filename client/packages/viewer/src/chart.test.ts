import { describe, expect, it, vi } from "vitest";

const embed = vi.fn(async () => ({}));
vi.mock("vega-embed", () => ({ default: embed }));
const formats = vi.fn();
vi.mock("vega", () => ({ loader: () => ({ load: null, sanitize: null }), formats }));

describe("lazy chart module", () => {
  it("draws without eval (ast: true), as SVG, with no actions and no network", async () => {
    const { renderChart } = await import("./lazy/chart.ts");
    const el = document.createElement("div");
    const spec = { mark: "bar" };
    await renderChart(el, spec);
    const calls = embed.mock.calls as unknown as [HTMLElement, unknown, Record<string, unknown>][];
    const [target, passed, opts] = calls[0]!;
    expect(target).toBe(el);
    expect(passed).toBe(spec);
    expect(opts).toMatchObject({ ast: true, actions: false, renderer: "svg" });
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
    expect(calls[0]![1]).toEqual({ mark: "bar" });
  });
});
