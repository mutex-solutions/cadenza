// The real Vega, as a chart in an artifact reaches it.
import { expect, it } from "vitest";
import { renderChart } from "./chart.ts";

it("the picture in a chart's tooltip has an address and nothing else of the chart's making", async () => {
  const el = document.createElement("div");
  document.body.append(el);
  await renderChart(el, {
    data: { values: [{ a: "word", image: 'data:x" alt="added' }] },
    mark: { type: "text", tooltip: { content: "data" } },
    encoding: { text: { field: "a" } },
  });
  const word = el.querySelector(".mark-text text")!;
  for (const type of ["pointerover", "pointermove", "mouseover", "mousemove"]) word.dispatchEvent(new MouseEvent(type, { bubbles: true }));
  const picture = document.querySelector("#vg-tooltip-element img")!;
  expect(picture.getAttributeNames()).toEqual(["src"]);
  expect(picture.getAttribute("src")).toContain("added");
  el.remove();
});
