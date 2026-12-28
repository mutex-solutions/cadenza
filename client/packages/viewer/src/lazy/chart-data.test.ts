// The real Vega, as a chart in an artifact reaches it.
import { expect, it, vi } from "vitest";
import { renderChart } from "./chart.ts";

/** The words a chart draws after its own expression changed its data. */
async function wordsAfter(change: string): Promise<string[]> {
  const el = document.createElement("div");
  document.body.append(el);
  await renderChart(el, {
    $schema: "https://vega.github.io/schema/vega-lite/v6.json",
    params: [{ name: "changed", expr: change }],
    data: { name: "rows", values: [{ a: "first" }] },
    mark: "text",
    encoding: { text: { field: "a" } },
  });
  const words = [...el.querySelectorAll(".mark-text text")].map((t) => t.textContent ?? "");
  el.remove();
  return words;
}

it("a chart can change its data, but never put a function in it", async () => {
  const said = vi.spyOn(console, "error").mockImplementation(() => undefined);
  try {
    expect(await wordsAfter("modify('rows', [{a: 'second'}])")).toEqual(["first", "second"]);
    // Vega calls a function given as rows to remove; one kept as data could be given later.
    for (const change of ["modify('rows', ['x'.trim])", "modify('rows', null, 'x'.trim)"]) {
      const words = await wordsAfter(change).catch((e: unknown) => [String(e)]);
      const all = [...words, ...said.mock.calls.flat().map(String)].join("\n");
      expect(all, change).toContain("must be data, not a function");
      said.mockClear();
    }
  } finally {
    said.mockRestore();
  }
});
